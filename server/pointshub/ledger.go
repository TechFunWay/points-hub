package pointshub

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/eventbus"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func nowUTC() time.Time { return time.Now() }

// normalizeTags 清洗标签：去空白、去空值、去重，最多 8 个、单个不超过 16 字。
// 标签只做展示与检索辅助，不参与任何积分计算。
func normalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || len([]rune(t)) > 16 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func publishLedgerAdded(memberID uint, delta int, category string) {
	eventbus.Publish(eventbus.Event{Topic: "pointshub.ledger.added", ActorID: memberID, Data: map[string]interface{}{"delta": delta, "category": category}})
}

// handleCreateLedger 管理员录入奖惩（FR-005/006）：分值正整数，方向由类型决定；
// allow_negative=false 时扣分不得把余额打成负数。append-only：只插入，不改不删。
func handleCreateLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			MemberID uint     `json:"member_id"`
			Reward   bool     `json:"reward"`
			Amount   int      `json:"amount"`
			Category string   `json:"category"`
			Reason   string   `json:"reason"`
			Tags     []string `json:"tags"`
			Source   string   `json:"source"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.MemberID == 0 || req.Amount <= 0 || req.Amount > 100000 {
			response.ErrorBadRequest(c, "请选择成员并填入 1-100000 的分值")
			return
		}
		var m Member
		if err := db.First(&m, req.MemberID).Error; err != nil {
			response.ErrorNotFound(c, "成员不存在")
			return
		}
		if m.Status != "active" {
			response.ErrorForbidden(c, "成员已停用，不能录入积分")
			return
		}
		delta := req.Amount
		if !req.Reward {
			delta = -req.Amount
		}
		if delta < 0 && !businessconfig.Bool(db, "allow_negative") {
			if balanceOf(db, m.ID)+delta < 0 {
				response.Error(c, 422, CodeBalanceNotEnough, "该成员余额不足，且当前配置不允许扣成负分")
				return
			}
		}
		category := strings.TrimSpace(req.Category)
		if category == "" {
			category = "奖励加分"
			if !req.Reward {
				category = "处罚扣分"
			}
		}
		source := "admin_manual"
		if strings.TrimSpace(req.Source) == "admin_scan" {
			source = "admin_scan"
		}
		row := Ledger{MemberID: m.ID, Delta: delta, Category: category, Reason: strings.TrimSpace(req.Reason), Tags: normalizeTags(req.Tags), Source: source, OperatorID: c.GetUint("userID"), OperatorName: c.GetString("username"), OccurredAt: nowUTC()}
		if err := db.Create(&row).Error; err != nil {
			response.ErrorInternal(c, "录入失败，请重试")
			return
		}
		publishLedgerAdded(m.ID, delta, category)
		detail := fmt.Sprintf("为 %s 录入 %+d 分（%s）", memberAuditLabel(&m), delta, category)
		if row.Reason != "" {
			detail += "，原因：" + row.Reason
		}
		audit.Log(db, c, "pointshub_ledger_create", "ledger", row.ID, detail)
		response.Success(c, gin.H{"row": row, "balance": balanceOf(db, m.ID)})
	}
}

// handleBatchCreateLedger 批量录入（逐人不同分值）：一页里每人各填分值、分类、备注。
// 逐人校验状态与余额，合法的落账、不合法的一并返回原因，避免一个人不合格导致整批白填。
func handleBatchCreateLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Items []struct {
				MemberID uint     `json:"member_id"`
				Reward   bool     `json:"reward"`
				Amount   int      `json:"amount"`
				Category string   `json:"category"`
				Reason   string   `json:"reason"`
				Tags     []string `json:"tags"`
			} `json:"items"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
			response.ErrorBadRequest(c, "请至少添加一位成员")
			return
		}
		if len(req.Items) > 500 {
			response.ErrorBadRequest(c, "单次最多批量录入 500 人")
			return
		}

		ids := make([]uint, 0, len(req.Items))
		seen := map[uint]bool{}
		for _, it := range req.Items {
			if it.MemberID > 0 && !seen[it.MemberID] {
				seen[it.MemberID] = true
				ids = append(ids, it.MemberID)
			}
		}
		var members []Member
		db.Where("id IN ?", ids).Find(&members)
		byID := make(map[uint]Member, len(members))
		for _, m := range members {
			byID[m.ID] = m
		}
		allowNegative := businessconfig.Bool(db, "allow_negative")

		// 余额一次聚合查出，避免循环里逐人 SELECT。
		type balanceRow struct {
			MemberID uint
			Total    int
		}
		var sums []balanceRow
		db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(delta), 0) AS total").Where("member_id IN ?", ids).Group("member_id").Scan(&sums)
		balances := make(map[uint]int, len(sums))
		for _, s := range sums {
			balances[s.MemberID] = s.Total
		}

		operatorID := c.GetUint("userID")
		operatorName := c.GetString("username")
		occurredAt := nowUTC()
		rows := make([]Ledger, 0, len(req.Items))
		failed := make([]gin.H, 0)
		processed := map[uint]bool{}
		for _, it := range req.Items {
			if it.MemberID == 0 || processed[it.MemberID] {
				continue
			}
			processed[it.MemberID] = true
			m, ok := byID[it.MemberID]
			if !ok {
				failed = append(failed, gin.H{"member_id": it.MemberID, "message": "成员不存在"})
				continue
			}
			if it.Amount <= 0 || it.Amount > 100000 {
				failed = append(failed, gin.H{"member_id": m.ID, "member_code": m.Code, "member_name": m.Name, "message": "分值需为 1-100000"})
				continue
			}
			if m.Status != "active" {
				failed = append(failed, gin.H{"member_id": m.ID, "member_code": m.Code, "member_name": m.Name, "message": "成员已停用"})
				continue
			}
			delta := it.Amount
			if !it.Reward {
				delta = -it.Amount
			}
			if delta < 0 && !allowNegative && balances[m.ID]+delta < 0 {
				failed = append(failed, gin.H{"member_id": m.ID, "member_code": m.Code, "member_name": m.Name, "message": "余额不足，不允许扣成负分"})
				continue
			}
			category := strings.TrimSpace(it.Category)
			if category == "" {
				category = "奖励加分"
				if !it.Reward {
					category = "处罚扣分"
				}
			}
			rows = append(rows, Ledger{
				MemberID: m.ID, Delta: delta, Category: category, Reason: strings.TrimSpace(it.Reason),
				Tags: normalizeTags(it.Tags), Source: "admin_manual", OperatorID: operatorID,
				OperatorName: operatorName, OccurredAt: occurredAt,
			})
		}
		if len(rows) > 0 {
			if err := db.Create(&rows).Error; err != nil {
				response.ErrorInternal(c, "批量录入失败，请重试")
				return
			}
			for i := range rows {
				publishLedgerAdded(rows[i].MemberID, rows[i].Delta, rows[i].Category)
			}
		}
		if len(rows) > 0 {
			audit.Log(db, c, "pointshub_ledger_batch", "ledger", 0,
				fmt.Sprintf("批量录入积分：成功 %d 条，失败 %d 条", len(rows), len(failed)))
		}
		response.Success(c, gin.H{"success": len(rows), "failed": failed})
	}
}

// handleScanLedger 扫码带出成员（FR-007）：个人码 token 或手输查询码均可。
func handleScanLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Token     string `json:"token"`
			QueryCode string `json:"query_code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		var m Member
		q := db.Where("status = ?", "active")
		if t := strings.ToUpper(strings.TrimSpace(req.Token)); t != "" {
			q = q.Where("personal_token = ?", t)
		} else if qc := strings.ToUpper(strings.TrimSpace(req.QueryCode)); qc != "" {
			q = q.Where("credential = ?", qc)
		} else {
			response.ErrorBadRequest(c, "请扫码或输入查询码")
			return
		}
		if err := q.First(&m).Error; err != nil {
			response.ErrorNotFound(c, "未找到对应成员或已停用")
			return
		}
		response.Success(c, memberView(&m, balanceOf(db, m.ID)))
	}
}

var errLedgerUndoMissing = errors.New("ledger missing")
var errLedgerUndoBlocked = errors.New("ledger undo blocked")

// ledgerUndoBlockReason 判断一条流水能否在积分录入列表里直接撤销。
// 兑换产生的流水关联兑换单、库存与冻结/返还流程，必须走兑换审核，不能单删流水。
func ledgerUndoBlockReason(l *Ledger) string {
	if l.RedemptionID != nil || strings.HasPrefix(strings.ToLower(strings.TrimSpace(l.Source)), "redeem") {
		return "该记录来自礼品兑换，关系到兑换单和礼品库存，不能直接撤销；请到「兑换审核」里处理对应兑换单"
	}
	switch strings.TrimSpace(l.Source) {
	case "admin_manual", "admin_scan", "import":
		return ""
	default:
		return "该记录来源不支持直接撤销"
	}
}

// handleUndoLedger 撤销一条录错的积分流水：软删除原记录，余额/榜单/统计按流水实时重算。
// 校验：兑换关联流水不可撤销；撤销后余额会变负且不允许负分时拦截并提示先处理关联兑换。
func handleUndoLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uint(utils.Atoi(c.Param("id"), 0))
		if id == 0 {
			response.ErrorBadRequest(c, "无效的流水编号")
			return
		}
		var result gin.H
		var undoMember, undoCategory string
		var undoDelta, undoBalance int
		err := db.Transaction(func(tx *gorm.DB) error {
			var l Ledger
			if err := tx.First(&l, id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errLedgerUndoMissing
				}
				return err
			}
			if reason := ledgerUndoBlockReason(&l); reason != "" {
				c.Set("ledgerUndoMessage", reason)
				return errLedgerUndoBlocked
			}
			var m Member
			memberName := ""
			if err := tx.First(&m, l.MemberID).Error; err == nil {
				memberName = m.Name
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			after := balanceOf(tx, l.MemberID) - l.Delta
			if after < 0 && !businessconfig.Bool(tx, "allow_negative") {
				c.Set("ledgerUndoMessage", fmt.Sprintf("撤销后该成员余额会变成 %d 分；这笔积分已被使用，且当前配置不允许负分，请先处理相关兑换或到「业务配置」开启允许负分", after))
				return errLedgerUndoBlocked
			}
			res := tx.Delete(&Ledger{}, id)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errLedgerUndoMissing
			}
			undoMember, undoDelta, undoBalance, undoCategory = memberName, l.Delta, after, l.Category
			result = gin.H{
				"id": l.ID, "member_id": l.MemberID, "member_name": memberName,
				"delta": l.Delta, "balance": after,
			}
			return nil
		})
		if errors.Is(err, errLedgerUndoMissing) {
			response.ErrorNotFound(c, "该记录不存在或已撤销，请刷新列表")
			return
		}
		if errors.Is(err, errLedgerUndoBlocked) {
			msg := c.GetString("ledgerUndoMessage")
			response.Error(c, 422, CodeLedgerUndoBlocked, msg)
			return
		}
		if err != nil {
			response.ErrorInternal(c, "撤销失败，请重试")
			return
		}
		audit.Log(db, c, "pointshub_ledger_undo", "ledger", id,
			fmt.Sprintf("撤销积分流水 #%d：%s %+d 分（%s），撤销后余额 %d 分", id, undoMember, undoDelta, undoCategory, undoBalance))
		response.Success(c, result)
	}
}

// handleListLedger 流水查询（FR-022）：多维筛选 + 日期范围 + 排序 + 分页。
// 列表要显示「是谁的积分」，所以按本页成员一次性查出姓名与编号，避免 N+1。
func handleListLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 20))
		q := ledgerFilters(db, c)
		var total int64
		q.Count(&total)
		var rows []Ledger
		applyLedgerSort(q, c).Offset((page - 1) * size).Limit(size).Find(&rows)
		response.SuccessPage(c, ledgerViews(db, rows), total, page, size)
	}
}

// ledgerFilters 统一列表与导出的筛选口径，避免两处条件不一致。
func ledgerFilters(db *gorm.DB, c *gin.Context) *gorm.DB {
	q := db.Model(&Ledger{})
	if mid := c.Query("member_id"); mid != "" {
		if id, err := strconv.ParseUint(mid, 10, 64); err == nil {
			q = q.Where("member_id = ?", id)
		}
	}
	if cat := c.Query("category"); cat != "" {
		q = q.Where("category = ?", cat)
	}
	if src := c.Query("source"); src != "" {
		q = q.Where("source = ?", src)
	}
	switch c.Query("direction") {
	case "plus":
		q = q.Where("delta > 0")
	case "minus":
		q = q.Where("delta < 0")
	}
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("member_id IN (SELECT id FROM pointshub_members WHERE code LIKE ? OR name LIKE ?) OR reason LIKE ? OR tags LIKE ?", like, like, like, like)
	}
	if c.Query("negative_members") == "1" {
		q = q.Where("member_id IN (SELECT member_id FROM pointshub_ledger WHERE deleted_at IS NULL GROUP BY member_id HAVING COALESCE(SUM(delta),0) < 0)")
	}
	// 日期范围按本地自然日：from 含当天 00:00，to 含当天 23:59（用 < 次日 00:00 表达）。
	if from, ok := parseLedgerTime(c.Query("from")); ok {
		q = q.Where("occurred_at >= ?", from)
	}
	if to, ok := parseLedgerTime(c.Query("to")); ok {
		q = q.Where("occurred_at < ?", to.AddDate(0, 0, 1))
	}
	return q
}

// applyLedgerSort 支持时间与分值两个维度的升降序。
func applyLedgerSort(q *gorm.DB, c *gin.Context) *gorm.DB {
	switch c.Query("sort") {
	case "oldest":
		return q.Order("id ASC")
	case "points_desc":
		return q.Order("delta DESC, id DESC")
	case "points_asc":
		return q.Order("delta ASC, id DESC")
	default:
		return q.Order("id DESC")
	}
}

// ledgerViews 给流水补齐成员姓名与编号，列表可直接展示「是谁的记录」。
func ledgerViews(db *gorm.DB, rows []Ledger) []gin.H {
	ids := make([]uint, 0, len(rows))
	seen := map[uint]bool{}
	for i := range rows {
		if !seen[rows[i].MemberID] {
			seen[rows[i].MemberID] = true
			ids = append(ids, rows[i].MemberID)
		}
	}
	members := map[uint]Member{}
	if len(ids) > 0 {
		var list []Member
		db.Where("id IN ?", ids).Find(&list)
		for i := range list {
			members[list[i].ID] = list[i]
		}
	}
	items := make([]gin.H, 0, len(rows))
	for i := range rows {
		r := rows[i]
		m := members[r.MemberID]
		tags := r.Tags
		if tags == nil {
			tags = []string{}
		}
		undoReason := ledgerUndoBlockReason(&r)
		items = append(items, gin.H{
			"id": r.ID, "member_id": r.MemberID, "member_name": m.Name, "member_code": m.Code,
			"delta": r.Delta, "category": r.Category, "reason": r.Reason, "tags": tags,
			"source": r.Source, "operator_id": r.OperatorID, "operator_name": r.OperatorName,
			"occurred_at": r.OccurredAt, "created_at": r.CreatedAt,
			"can_undo": undoReason == "", "undo_reason": undoReason,
		})
	}
	return items
}

// handleMemberLedger 指定成员全部流水（FR-020）。
func handleMemberLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 20))
		q := db.Model(&Ledger{}).Where("member_id = ?", m.ID)
		var total int64
		q.Count(&total)
		var rows []Ledger
		q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		response.SuccessPage(c, rows, total, page, size)
	}
}
