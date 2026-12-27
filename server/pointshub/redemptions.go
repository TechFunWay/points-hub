package pointshub

import (
	"errors"
	"fmt"
	"github.com/TechFunWay/fungo/core/audit"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var errRedeemDone = errors.New("already handled")
var errRedeemBad = errors.New("check failed")

// redemptionMemberView 成员端兑换记录视图：待处理的兑换单一并返回可直接扫码/打开的兑换链接。
// 链接基址统一走 publicBaseURL，网关入口下自动换成应用直连地址，避免生成只能在飞牛登录态里打开的地址。
func redemptionMemberView(c *gin.Context, r *Redemption) gin.H {
	v := redemptionView(r)
	if r.Status == "pending" && r.QrToken != nil && *r.QrToken != "" {
		v["qr_url"] = publicBaseURL(c) + "/#/r/" + *r.QrToken
	}
	return v
}

func redemptionView(r *Redemption) gin.H {
	return gin.H{
		"id": r.ID, "member_id": r.MemberID, "member_name": r.MemberName, "member_code": r.MemberCode, "member_balance": r.MemberBalance,
		"reward_id": r.RewardID, "reward_name": r.RewardName, "cost_snapshot": r.CostSnapshot, "quantity": r.Quantity, "total_cost": r.TotalCost,
		"status": r.Status, "applicant_remark": r.ApplicantRemark, "decided_by": r.DecidedBy, "decided_by_name": r.DecidedByName,
		"decided_at": r.DecidedAt, "fulfilled_at": r.FulfilledAt, "decision_remark": r.DecisionRemark, "created_at": r.CreatedAt,
		"qr_token": r.QrToken, "qr_valid": r.Status == "pending" && r.QrToken != nil && *r.QrToken != "",
	}
}

// newRedemptionToken 生成兑换凭证二维码的随机令牌（32~48 位字母数字）。
func newRedemptionToken(db *gorm.DB) string {
	for attempt := 0; attempt < 50; attempt++ {
		tok := randFrom(digitsOnly+lettersOnly, 32)
		var count int64
		if err := db.Model(&Redemption{}).Where("qr_token = ?", tok).Count(&count).Error; err != nil {
			continue
		}
		if count == 0 {
			return tok
		}
	}
	return randFrom(digitsOnly+lettersOnly, 48)
}

// normalizeRedemptionQrToken 从扫到的二维码文本里取出兑换令牌：支持完整链接
// （...#/r/<token>）与裸令牌两种写法。
func normalizeRedemptionQrToken(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "#/r/"); i >= 0 {
		s = s[i+4:]
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	return strings.Trim(strings.TrimSpace(s), "/")
}

// handleScanRedemption 管理端扫兑换二维码：按令牌认出兑换单并返回信息。
// 只有 pending 的兑换单二维码有效；已发放 / 已驳回后二维码一律失效。
func handleScanRedemption(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Token string `json:"token"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		tok := normalizeRedemptionQrToken(req.Token)
		if tok == "" {
			response.ErrorBadRequest(c, "请扫描兑换二维码或输入兑换码")
			return
		}
		var r Redemption
		if err := db.Where("qr_token = ?", tok).First(&r).Error; err != nil {
			response.ErrorNotFound(c, "兑换二维码无效或已失效")
			return
		}
		if r.Status != "pending" {
			msg := "该兑换二维码已失效"
			switch r.Status {
			case "approved":
				msg += "：已确认发放"
			case "rejected":
				msg += "：已驳回"
			}
			response.Error(c, 409, CodeRedemptionHandled, msg)
			return
		}
		response.Success(c, redemptionView(&r))
	}
}

// backfillRedemptionQrTokens 给升级前已存在、还没有兑换码的待处理兑换单补发令牌。
// 幂等：只补 qr_token 为空的行；已处理（approved/rejected）的旧单不补，保持失效。
func backfillRedemptionQrTokens(db *gorm.DB) error {
	var rows []Redemption
	if err := db.Where("status = ? AND (qr_token IS NULL OR qr_token = '')", "pending").Find(&rows).Error; err != nil {
		return err
	}
	for i := range rows {
		tok := newRedemptionToken(db)
		if err := db.Model(&Redemption{}).Where("id = ? AND qr_token IS NULL", rows[i].ID).Update("qr_token", tok).Error; err != nil {
			return err
		}
	}
	return nil
}

// redeemInTx 单事务扣减（设计 4.3）：锁单置通过→重查成员权益→校验→写流水→条件扣库存。
// 条件更新 WHERE status=pending 保证并发只有一个成功；strict 不足即整体回滚。
func redeemInTx(db *gorm.DB, id uint, actorID uint, actorName string, allowOverdraw bool) (*Redemption, string, error) {
	var done *Redemption
	var msg string
	err := db.Transaction(func(tx *gorm.DB) error {
		var r Redemption
		if e := tx.First(&r, id).Error; e != nil {
			msg = "兑换单不存在"
			return e
		}
		if r.Status != "pending" {
			msg = "该兑换单已处理，请刷新查看"
			return errRedeemDone
		}
		var m Member
		if e := tx.First(&m, r.MemberID).Error; e != nil || m.Status != "active" {
			msg = "成员已停用或不存在"
			return errRedeemBad
		}
		var rw Reward
		if e := tx.First(&rw, r.RewardID).Error; e != nil || !rw.Active {
			msg = "权益已下架或不存在"
			return errRedeemBad
		}
		// 提交时已冻结的积分不再重复扣，通过即把冻结流水转正。
		var freeze Ledger
		hasFreeze := tx.Where("redemption_id = ? AND source = ?", r.ID, "redeem_freeze").First(&freeze).Error == nil
		if !allowOverdraw {
			// 已冻结的兑换单余额在提交时扣过，不能再按当前余额判不足。
			if !hasFreeze && balanceOf(tx, m.ID) < r.TotalCost {
				msg = "成员当前积分不足，先别发实物"
				return errRedeemBad
			}
			if rw.Stock != nil && *rw.Stock < r.Quantity {
				msg = "库存不足"
				return errRedeemBad
			}
		}
		now := time.Now()
		upd := map[string]interface{}{"status": "approved", "decided_by": actorID, "decided_by_name": actorName, "decided_at": &now, "fulfilled_at": &now, "member_balance": balanceOf(tx, m.ID)}
		res := tx.Model(&Redemption{}).Where("id = ? AND status = ?", id, "pending").Updates(upd)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			msg = "该兑换单已处理，请刷新查看"
			return errRedeemDone
		}
		if hasFreeze {
			if e := tx.Model(&Ledger{}).Where("id = ?", freeze.ID).Updates(map[string]interface{}{
				"source": "redeem", "reason": strings.TrimSpace("兑换 " + r.RewardName + " ×" + itoa(r.Quantity)),
				"operator_id": actorID, "operator_name": actorName,
			}).Error; e != nil {
				return e
			}
		} else {
			led := Ledger{MemberID: m.ID, Delta: -r.TotalCost, Category: "redeem", Reason: strings.TrimSpace("兑换 " + r.RewardName + " ×" + itoa(r.Quantity)), Source: "redeem", OperatorID: actorID, OperatorName: actorName, RedemptionID: &r.ID, OccurredAt: now}
			if e := tx.Create(&led).Error; e != nil {
				return e
			}
		}
		if rw.Stock != nil {
			sres := tx.Model(&Reward{}).Where("id = ? AND stock >= ?", rw.ID, r.Quantity).Update("stock", gorm.Expr("stock - ?", r.Quantity))
			if sres.Error != nil {
				return sres.Error
			}
			if sres.RowsAffected != 1 {
				msg = "库存不足"
				return errRedeemBad
			}
			newStock := *rw.Stock - r.Quantity
			rw.Stock = &newStock
			if e := addRewardStockLog(tx, &rw, -r.Quantity, "redeem", "兑换发放："+m.Name+"（"+m.Code+"）", actorID, actorName, &r.ID, now); e != nil {
				return e
			}
		}
		tx.First(&r, id)
		done = &r
		return nil
	})
	if err != nil && done == nil && msg == "" {
		msg = "处理失败，请重试"
	}
	return done, msg, err
}

// handleApplyRedemption 成员提交兑换（FR-012/013）：申请不冻结余额库存；按配置进待审队列或即时系统审核。
func handleApplyRedemption(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		var req struct {
			RewardID uint   `json:"reward_id"`
			Quantity int    `json:"quantity"`
			Remark   string `json:"remark"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.RewardID == 0 {
			response.ErrorBadRequest(c, "请选择权益")
			return
		}
		qty := req.Quantity
		if qty < 1 {
			qty = 1
		}
		if qty > 1 && !businessconfig.Bool(db, "allow_multi_quantity") {
			response.ErrorBadRequest(c, "当前配置不允许一次兑换多件")
			return
		}
		var rw Reward
		if err := db.First(&rw, req.RewardID).Error; err != nil || !rw.Active {
			response.ErrorBadRequest(c, "权益不存在或已下架")
			return
		}
		total := rw.Cost * qty
		balance := balanceOf(db, m.ID)
		if balance < total && businessconfig.String(db, "insufficient_policy") == "strict" {
			response.Error(c, 422, CodeBalanceNotEnough, "可用积分不足，不能提交兑换")
			return
		}
		if rw.Stock != nil && *rw.Stock < qty {
			response.Error(c, 422, CodeStockNotEnough, "库存不足")
			return
		}
		qrTok := newRedemptionToken(db)
		r := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, MemberBalance: balance, RewardID: rw.ID, RewardName: rw.Name, CostSnapshot: rw.Cost, Quantity: qty, TotalCost: total, Status: "pending", ApplicantRemark: strings.TrimSpace(req.Remark), QrToken: &qrTok}
		needApproval := businessconfig.Bool(db, "approval_enabled")
		pendingFirst := needApproval && businessconfig.String(db, "approval_timing") != "on_submit"
		// 待审场景提交即冻结积分：余额立刻扣减，审核通过转正、驳回原额返还，
		// 否则余额不变可以反复提交兑换。
		if err := db.Transaction(func(tx *gorm.DB) error {
			bal := balanceOf(tx, m.ID)
			if bal < total && businessconfig.String(db, "insufficient_policy") == "strict" {
				return errRedeemBad
			}
			r.MemberBalance = bal
			if e := tx.Create(&r).Error; e != nil {
				return e
			}
			if !pendingFirst {
				return nil
			}
			led := Ledger{MemberID: m.ID, Delta: -total, Category: "redeem", Reason: strings.TrimSpace("兑换 " + rw.Name + " ×" + itoa(qty)), Source: "redeem_freeze", RedemptionID: &r.ID, OperatorName: "成员提交", OccurredAt: time.Now()}
			return tx.Create(&led).Error
		}); err != nil {
			if errors.Is(err, errRedeemBad) {
				response.Error(c, 422, CodeBalanceNotEnough, "可用积分不足，不能提交兑换")
				return
			}
			response.ErrorInternal(c, "提交失败，请重试")
			return
		}
		if pendingFirst {
			publishLedgerAdded(m.ID, -total, "redeem")
			response.Success(c, redemptionMemberView(c, &r))
			return
		}
		actor := "系统审核"
		if !needApproval {
			actor = "自动发放"
		}
		done, msg, _ := redeemInTx(db, r.ID, 0, actor, businessconfig.String(db, "insufficient_policy") == "lenient")
		if done == nil {
			if msg != "" {
				response.Error(c, 422, CodeBalanceNotEnough, msg)
				return
			}
			response.ErrorInternal(c, "自动发放失败，请到后台人工审核")
			return
		}
		publishLedgerAdded(m.ID, -total, "redeem")
		response.Success(c, redemptionMemberView(c, done))
	}
}

// handleMyRedemptions 我的申请（FR-018：只看自己）。
func handleMyRedemptions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 20))
		q := db.Model(&Redemption{}).Where("member_id = ?", m.ID)
		var total int64
		q.Count(&total)
		var rows []Redemption
		q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, redemptionMemberView(c, &rows[i]))
		}
		response.SuccessPage(c, items, total, page, size)
	}
}

// handleMyRewards 商城列表：can_redeem 实时计算门槛与库存（FR-012）。
func handleMyRewards(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		var rows []Reward
		db.Where("active = ?", true).Order("cost ASC, id DESC").Find(&rows)
		balance := balanceOf(db, m.ID)
		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			r := rows[i]
			can := balance >= r.Cost && (r.Stock == nil || *r.Stock > 0)
			items = append(items, gin.H{"id": r.ID, "name": r.Name, "kind": r.Kind, "image": r.Image, "cost": r.Cost, "stock": r.Stock, "can_redeem": can})
		}
		response.Success(c, gin.H{"items": items})
	}
}

// handleListRedemptions 管理端兑换单列表（FR-022）：按状态/成员筛选。
func handleListRedemptions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 20))
		q := db.Model(&Redemption{})
		if st := c.Query("status"); st == "pending" || st == "approved" || st == "rejected" {
			q = q.Where("status = ?", st)
		}
		if kw := strings.TrimSpace(c.Query("q")); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("member_code LIKE ? OR member_name LIKE ? OR reward_name LIKE ?", like, like, like)
		}
		var total int64
		q.Count(&total)
		var rows []Redemption
		q.Order("CASE status WHEN 'pending' THEN 0 ELSE 1 END, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, redemptionView(&rows[i]))
		}
		response.SuccessPage(c, items, total, page, size)
	}
}

// handleApproveRedemption 通过并发放（FR-013/KD-006/strict 已确认）：单事务扣积分+扣库存+改状态。
func handleApproveRedemption(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uint(utils.Atoi(c.Param("id"), 0))
		allowOver := businessconfig.String(db, "insufficient_policy") == "lenient"
		done, msg, err := redeemInTx(db, id, c.GetUint("userID"), c.GetString("username"), allowOver)
		if done == nil {
			if errors.Is(err, errRedeemDone) {
				response.Error(c, 409, CodeRedemptionHandled, msg)
				return
			}
			if msg != "" && err != nil && !errors.Is(err, errRedeemBad) {
				response.Error(c, 409, CodeRedemptionHandled, msg)
				return
			}
			if msg == "" {
				msg = "审核失败，请刷新重试"
			}
			response.Error(c, 422, CodeBalanceNotEnough, msg)
			return
		}
		publishLedgerAdded(done.MemberID, -done.TotalCost, "redeem")
		audit.Log(db, c, "pointshub_redemption_approve", "redemption", done.ID,
			fmt.Sprintf("通过兑换申请 #%d：%s 兑换 %s ×%d，扣 %d 分", done.ID, done.MemberName, done.RewardName, done.Quantity, done.TotalCost))
		response.Success(c, redemptionView(done))
	}
}

// handleRejectRedemption 驳回：改状态并原额返还提交时冻结的积分（无冻结流水则不动）。
func handleRejectRedemption(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := utils.Atoi(c.Param("id"), 0)
		var req struct {
			Remark string `json:"remark"`
		}
		_ = c.ShouldBindJSON(&req)
		now := time.Now()
		var r Redemption
		var refunded int
		err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&Redemption{}).Where("id = ? AND status = ?", id, "pending").Updates(map[string]interface{}{"status": "rejected", "decided_by": c.GetUint("userID"), "decided_by_name": c.GetString("username"), "decided_at": &now, "decision_remark": strings.TrimSpace(req.Remark)})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errRedeemDone
			}
			tx.First(&r, id)
			var freeze Ledger
			if tx.Where("redemption_id = ? AND source = ?", id, "redeem_freeze").First(&freeze).Error != nil {
				return nil
			}
			refunded = -freeze.Delta
			refund := Ledger{MemberID: r.MemberID, Delta: refunded, Category: "redeem", Reason: strings.TrimSpace("兑换驳回返还 " + r.RewardName + " ×" + itoa(r.Quantity)), Source: "redeem_refund", RedemptionID: &r.ID, OperatorID: c.GetUint("userID"), OperatorName: c.GetString("username"), OccurredAt: now}
			return tx.Create(&refund).Error
		})
		if errors.Is(err, errRedeemDone) {
			response.Error(c, 409, CodeRedemptionHandled, "该兑换单已处理，请刷新查看")
			return
		}
		if err != nil {
			response.ErrorInternal(c, "驳回失败")
			return
		}
		if refunded > 0 {
			publishLedgerAdded(r.MemberID, refunded, "redeem")
		}
		detail := fmt.Sprintf("驳回兑换申请 #%d：%s 兑换 %s ×%d", r.ID, r.MemberName, r.RewardName, r.Quantity)
		if refunded > 0 {
			detail += fmt.Sprintf("，返还冻结积分 %d 分", refunded)
		}
		if remark := strings.TrimSpace(req.Remark); remark != "" {
			detail += "，原因：" + remark
		}
		audit.Log(db, c, "pointshub_redemption_reject", "redemption", r.ID, detail)
		response.Success(c, redemptionView(&r))
	}
}
