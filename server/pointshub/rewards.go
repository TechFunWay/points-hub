package pointshub

import (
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

type rewardPayload struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Image string `json:"image"`
	Cost  int    `json:"cost"`
	Stock *int   `json:"stock"`
}

var rewardKindLabels = map[string]string{"physical": "实物", "voucher": "券码", "entitlement": "权益"}

// allowedRewardKinds 返回当前业务配置允许的权益类型；缺省只允许实物，与配置默认值一致。
func allowedRewardKinds(db *gorm.DB) []string {
	allowed := businessconfig.Strings(db, "reward_kinds")
	if len(allowed) == 0 {
		allowed = []string{"physical"}
	}
	return allowed
}

func rewardKindAllowed(allowed []string, kind string) bool {
	for _, a := range allowed {
		if a == kind {
			return true
		}
	}
	return false
}

func disabledRewardKindMessage(kind string) string {
	if label, ok := rewardKindLabels[kind]; ok {
		return "当前未启用「" + label + "」类型，请到「业务配置 → 权益类型」勾选启用，或改选其他已启用类型"
	}
	return "不支持的权益类型：" + kind
}

func (p rewardPayload) apply(db *gorm.DB, r *Reward) string {
	name := strings.TrimSpace(p.Name)
	if name == "" || len(name) > 128 {
		return "名称必填且不超过 128 字"
	}
	if p.Cost <= 0 {
		return "所需积分必须为正整数"
	}
	kind := strings.TrimSpace(p.Kind)
	if kind == "" {
		kind = "physical"
	}
	// 已存在的礼品保留原类型时必须可继续编辑：配置收窄只限制新建或改类型，
	// 不能把历史礼品变成「改个名字都保存不了」。
	keepExistingKind := r.ID != 0 && kind == r.Kind
	if !rewardKindAllowed(allowedRewardKinds(db), kind) && !keepExistingKind {
		return disabledRewardKindMessage(kind)
	}
	stock := p.Stock
	if businessconfig.Bool(db, "stock_enabled") {
		if stock != nil && *stock < 0 {
			return "库存不能为负"
		}
	} else {
		stock = nil
	}
	r.Name, r.Kind, r.Image, r.Cost, r.Stock = name, kind, strings.TrimSpace(p.Image), p.Cost, stock
	return ""
}

func rewardView(r *Reward) gin.H {
	return gin.H{"id": r.ID, "name": r.Name, "kind": r.Kind, "image": r.Image, "cost": r.Cost, "stock": r.Stock, "active": r.Active, "created_at": r.CreatedAt}
}

// addRewardStockLog 记一笔礼品出入库明细；不限量礼品（stock=nil）不记流水。
func addRewardStockLog(tx *gorm.DB, r *Reward, delta int, kind, note string, operatorID uint, operatorName string, redemptionID *uint, at time.Time) error {
	if r.Stock == nil || delta == 0 {
		return nil
	}
	return tx.Create(&RewardStockLog{
		RewardID: r.ID, RewardName: r.Name, Delta: delta, Balance: *r.Stock,
		Kind: kind, Note: strings.TrimSpace(note), OperatorID: operatorID, OperatorName: operatorName,
		RedemptionID: redemptionID, OccurredAt: at,
	}).Error
}

// backfillStockLogs 给启用明细前已有库存的礼品补一条期初记录；已有明细的礼品跳过。
func backfillStockLogs(db *gorm.DB) error {
	var rewards []Reward
	if err := db.Where("stock IS NOT NULL AND stock > 0").Find(&rewards).Error; err != nil {
		return err
	}
	for i := range rewards {
		var cnt int64
		if err := db.Model(&RewardStockLog{}).Where("reward_id = ?", rewards[i].ID).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt > 0 {
			continue
		}
		r := &rewards[i]
		if err := addRewardStockLog(db, r, *r.Stock, "init", "期初库存（启用出入库明细时）", 0, "系统", nil, nowUTC()); err != nil {
			return err
		}
	}
	return nil
}

// handleRewardDetail 礼品详情：基础信息 + 累计出入库 + 最近 50 条明细。
func handleRewardDetail(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var r Reward
		if err := db.First(&r, utils.Atoi(c.Param("id"), 0)).Error; err != nil {
			response.ErrorNotFound(c, "权益不存在")
			return
		}
		type stockSum struct {
			TotalIn  int `gorm:"column:total_in"`
			TotalOut int `gorm:"column:total_out"`
		}
		var s stockSum
		db.Model(&RewardStockLog{}).
			Select("COALESCE(SUM(CASE WHEN delta > 0 THEN delta ELSE 0 END), 0) AS total_in, COALESCE(SUM(CASE WHEN delta < 0 THEN -delta ELSE 0 END), 0) AS total_out").
			Where("reward_id = ?", r.ID).Scan(&s)
		var logs []RewardStockLog
		db.Where("reward_id = ?", r.ID).Order("id DESC").Limit(50).Find(&logs)
		items := make([]gin.H, 0, len(logs))
		for i := range logs {
			l := logs[i]
			items = append(items, gin.H{
				"id": l.ID, "delta": l.Delta, "balance": l.Balance, "kind": l.Kind, "note": l.Note,
				"operator_name": l.OperatorName, "redemption_id": l.RedemptionID, "occurred_at": l.OccurredAt,
			})
		}
		response.Success(c, gin.H{
			"reward":  rewardView(&r),
			"summary": gin.H{"total_in": s.TotalIn, "total_out": s.TotalOut},
			"logs":    items,
		})
	}
}

func handleListRewards(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 50))
		q := db.Model(&Reward{})
		if c.Query("active_only") == "1" {
			q = q.Where("active = ?", true)
		}
		var total int64
		q.Count(&total)
		var rows []Reward
		q.Order("active DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, rewardView(&rows[i]))
		}
		response.Success(c, gin.H{
			"items":         items,
			"total":         total,
			"page":          page,
			"pageSize":      size,
			"allowed_kinds": allowedRewardKinds(db),
		})
	}
}

func handleCreateReward(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p rewardPayload
		if err := c.ShouldBindJSON(&p); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		r := Reward{Active: true}
		if msg := p.apply(db, &r); msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Create(&r).Error; e != nil {
				return e
			}
			if r.Stock != nil && *r.Stock > 0 {
				return addRewardStockLog(tx, &r, *r.Stock, "init", "新建礼品初始库存", c.GetUint("userID"), c.GetString("username"), nil, nowUTC())
			}
			return nil
		})
		if err != nil {
			response.ErrorInternal(c, "新增失败")
			return
		}
		detail := "新增礼品 " + r.Name
		if r.Stock != nil {
			detail += fmt.Sprintf("，初始库存 %d", *r.Stock)
		}
		audit.Log(db, c, "pointshub_reward_create", "reward", r.ID, detail)
		response.Success(c, rewardView(&r))
	}
}

func handleUpdateReward(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var r Reward
		if err := db.First(&r, utils.Atoi(c.Param("id"), 0)).Error; err != nil {
			response.ErrorNotFound(c, "权益不存在")
			return
		}
		var req struct {
			rewardPayload
			Active *bool `json:"active"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		oldName := r.Name
		oldStock, hadStock := 0, r.Stock != nil
		if hadStock {
			oldStock = *r.Stock
		}
		if msg := req.rewardPayload.apply(db, &r); msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		if req.Active != nil {
			r.Active = *req.Active
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Save(&r).Error; e != nil {
				return e
			}
			if r.Stock == nil {
				return nil
			}
			kind, note := "edit", "编辑礼品时调整库存"
			if !hadStock {
				kind, note = "init", "改为限量库存"
			}
			if *r.Stock == oldStock && hadStock {
				return nil
			}
			return addRewardStockLog(tx, &r, *r.Stock-oldStock, kind, note, c.GetUint("userID"), c.GetString("username"), nil, nowUTC())
		})
		if err != nil {
			response.ErrorInternal(c, "更新失败")
			return
		}
		name := r.Name
		if oldName != "" && oldName != r.Name {
			name = oldName + " → " + r.Name
		}
		audit.Log(db, c, "pointshub_reward_update", "reward", r.ID, "修改礼品 "+name)
		response.Success(c, rewardView(&r))
	}
}

// handleDeleteReward 删除权益；有兑换记录（非驳回）时拒绝，只能下架（记录永久保存）。
func handleDeleteReward(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := utils.Atoi(c.Param("id"), 0)
		var rewardName string
		var rw Reward
		if db.First(&rw, id).Error == nil {
			rewardName = rw.Name
		}
		var cnt int64
		db.Model(&Redemption{}).Where("reward_id = ? AND status <> ?", id, "rejected").Count(&cnt)
		if cnt > 0 {
			response.ErrorBadRequest(c, "该权益已有兑换记录，不能删除；请改为下架")
			return
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Delete(&RewardStockLog{}, "reward_id = ?", id).Error; e != nil {
				return e
			}
			return tx.Delete(&Reward{}, id).Error
		}); err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		if rewardName == "" {
			rewardName = "礼品 #" + itoa(id)
		}
		audit.Log(db, c, "pointshub_reward_delete", "reward", uint(id), "删除礼品 "+rewardName)
		response.Success(c, gin.H{"ok": true})
	}
}

func handleStockAdjust(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var r Reward
		if err := db.First(&r, utils.Atoi(c.Param("id"), 0)).Error; err != nil {
			response.ErrorNotFound(c, "权益不存在")
			return
		}
		var req struct {
			Delta int    `json:"delta"`
			Note  string `json:"note"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if req.Delta == 0 {
			response.ErrorBadRequest(c, "调整数量不能为 0")
			return
		}
		if r.Stock == nil {
			response.ErrorBadRequest(c, "不限量权益无需调整库存")
			return
		}
		nv := *r.Stock + req.Delta
		if nv < 0 {
			response.ErrorBadRequest(c, "库存不能为负")
			return
		}
		kind, note := "in", strings.TrimSpace(req.Note)
		if req.Delta < 0 {
			kind = "out"
		}
		if note == "" {
			if req.Delta > 0 {
				note = "手工入库"
			} else {
				note = "手工出库"
			}
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Model(&r).Update("stock", nv).Error; e != nil {
				return e
			}
			r.Stock = &nv
			return addRewardStockLog(tx, &r, req.Delta, kind, note, c.GetUint("userID"), c.GetString("username"), nil, nowUTC())
		})
		if err != nil {
			response.ErrorInternal(c, "调整失败")
			return
		}
		audit.Log(db, c, "pointshub_reward_stock", "reward", r.ID,
			fmt.Sprintf("调整礼品 %s 库存 %+d，现有库存 %d（%s）", r.Name, req.Delta, nv, note))
		response.Success(c, rewardView(&r))
	}
}
