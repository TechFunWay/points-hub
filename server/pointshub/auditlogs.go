package pointshub

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// memberAuditLabel 生成审计详情里易读的成员标识：姓名（编号）。
func memberAuditLabel(m *Member) string {
	if m == nil {
		return "成员"
	}
	if strings.TrimSpace(m.Code) == "" {
		return m.Name
	}
	return m.Name + "（" + m.Code + "）"
}

// auditActionLabels 把审计动作编码翻译成用户能看懂的中文操作名。
const (
	auditActionUserResetCred   = "pointshub_user_reset_password"
	auditActionAdminCredChange = "pointshub_admin_password"
)

var auditActionLabels = map[string]string{
	"pointshub_member_create":           "新增成员",
	"pointshub_member_update":           "修改成员",
	"pointshub_member_delete":           "删除成员",
	"pointshub_member_reset_credential": "重置成员凭证",
	"pointshub_member_set_password":     "重置成员密码",
	"pointshub_member_import":           "导入成员",
	"pointshub_ledger_create":           "录入积分",
	"pointshub_ledger_batch":            "批量录入积分",
	"pointshub_ledger_undo":             "撤销积分流水",
	"pointshub_ledger_import":           "导入积分流水",
	"pointshub_reward_create":           "新增礼品",
	"pointshub_reward_update":           "修改礼品",
	"pointshub_reward_delete":           "删除礼品",
	"pointshub_reward_stock":            "调整礼品库存",
	"pointshub_redemption_approve":      "通过兑换申请",
	"pointshub_redemption_reject":       "驳回兑换申请",
	"pointshub_user_create":             "新增管理员",
	"pointshub_user_update":             "修改管理员权限",
	"pointshub_user_delete":             "删除管理员",
	auditActionUserResetCred:            "重置管理员密码",
	auditActionAdminCredChange:          "修改本人登录密码",
	"pointshub_admin_account_update":    "修改本人本地账号",
	"pointshub_config_update":           "修改业务配置",
	"pointshub_system_config_update":    "修改系统配置",
	"pointshub_template_import":         "导入场景模板",
	"pointshub_migrate_run":             "执行数据库迁移",
	"pointshub_audit_cleanup":           "清理审计记录",
	"backup_dir_update":                 "修改备份目录",
	"backup_create":                     "创建备份",
	"backup_restore":                    "恢复备份",
	"backup_delete":                     "删除备份",
	"backup_upload":                     "上传备份",
	"backup_bundle_create":              "创建完整数据备份",
	"backup_bundle_restore":             "恢复完整数据备份",
	"backup_bundle_upload":              "上传完整数据备份",
	"backup_bundle_delete":              "删除完整数据备份",
	"backup_schedule_update":            "修改备份计划",
	"update_apply":                      "触发应用更新",
	"update_apply_failed":               "应用更新失败",
	"login":                             "登录后台",
	"logout":                            "退出登录",
	"login_failed":                      "登录失败",
	"login_locked":                      "登录失败次数过多",
	"password_reset":                    "重置用户密码",
	"user_update":                       "修改用户信息",
	"user_delete":                       "删除用户",
	"user_status":                       "切换用户状态",
	"user_super_transfer":               "移交超级管理员",
	"fnos_login":                        "飞牛授权登录",
	"fnos_bind":                         "绑定飞牛账号",
	"fnos_bind_self":                    "绑定飞牛账号",
	"fnos_set_account":                  "设置本地登录账号",
	"fnos_bind_locked":                  "飞牛绑定校验失败次数过多",
}

var auditTargetLabels = map[string]string{
	"member":     "成员",
	"ledger":     "积分流水",
	"reward":     "礼品",
	"redemption": "兑换单",
	"admin_user": "管理员",
	"config":     "配置",
	"system":     "系统",
	"backup":     "备份",
	"user":       "账号",
	"api":        "接口",
	"audit_log":  "审计记录",
}

func auditActionLabel(action string) string {
	if label, ok := auditActionLabels[action]; ok {
		return label
	}
	// 旧版本只留下 MutationLogger 的通用接口记录，尽量还原成可读操作名。
	legacy := []struct{ prefix, label string }{
		{"post_api_pointshub_admin_ledger", "录入积分（历史记录）"},
		{"delete_api_pointshub_admin_ledger", "撤销积分流水（历史记录）"},
		{"post_api_pointshub_admin_members", "新增成员（历史记录）"},
		{"patch_api_pointshub_admin_members", "修改成员（历史记录）"},
		{"post_api_pointshub_admin_rewards", "新增礼品（历史记录）"},
		{"put_api_pointshub_admin_rewards", "修改礼品（历史记录）"},
		{"delete_api_pointshub_admin_rewards", "删除礼品（历史记录）"},
		{"post_api_pointshub_admin_uploads", "上传文件（历史记录）"},
		{"put_api_pointshub_admin_backup-dir", "修改备份目录（历史记录）"},
		{"post_api_pointshub_admin_donate", "支持作者（历史记录）"},
	}
	for _, item := range legacy {
		if strings.HasPrefix(action, item.prefix) {
			return item.label
		}
	}
	return "数据操作"
}

func auditTargetLabel(targetType string) string {
	if label, ok := auditTargetLabels[targetType]; ok {
		return label
	}
	return targetType
}

type auditLogView struct {
	ID          uint   `json:"id"`
	UserID      uint   `json:"user_id"`
	Username    string `json:"username"`
	Action      string `json:"action"`
	ActionLabel string `json:"action_label"`
	TargetType  string `json:"target_type"`
	TargetLabel string `json:"target_label"`
	TargetID    uint   `json:"target_id"`
	Detail      string `json:"detail"`
	IP          string `json:"ip"`
	CreatedAt   string `json:"created_at"`
}

func auditView(row database.AuditLog) auditLogView {
	return auditLogView{
		ID: row.ID, UserID: row.UserID, Username: row.Username,
		Action: row.Action, ActionLabel: auditActionLabel(row.Action),
		TargetType: row.TargetType, TargetLabel: auditTargetLabel(row.TargetType),
		TargetID: row.TargetID, Detail: row.Detail, IP: row.IP,
		CreatedAt: row.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

func auditLogQuery(db *gorm.DB, c *gin.Context) *gorm.DB {
	q := db.Model(&database.AuditLog{})
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("username LIKE ? OR action LIKE ? OR detail LIKE ? OR target_type LIKE ? OR ip LIKE ?", like, like, like, like, like)
	}
	return q
}

// handleAuditLogs 应用内审计记录查询：默认仅超级管理员可看，普通管理员需超管授予 audit.view。
func handleAuditLogs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
		if page < 1 {
			page = 1
		}
		if size < 1 || size > 100 {
			size = 20
		}
		q := auditLogQuery(db, c)
		var total int64
		if err := q.Count(&total).Error; err != nil {
			response.ErrorInternal(c, "查询审计记录失败")
			return
		}
		var rows []database.AuditLog
		if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "查询审计记录失败")
			return
		}
		items := make([]auditLogView, 0, len(rows))
		for i := range rows {
			items = append(items, auditView(rows[i]))
		}
		response.Success(c, gin.H{"items": items, "total": total, "page": page, "size": size})
	}
}

// handleExportAuditLogs 导出当前筛选条件下的审计记录，最多 20000 条。
func handleExportAuditLogs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var rows []database.AuditLog
		if err := auditLogQuery(db, c).Order("id DESC").Limit(20000).Find(&rows).Error; err != nil {
			response.ErrorInternal(c, "导出审计记录失败")
			return
		}
		cells := [][]utils.CSVCell{{txt("时间"), txt("操作人"), txt("操作"), txt("对象"), txt("详情"), txt("IP")}}
		for i := range rows {
			r := auditView(rows[i])
			target := r.TargetLabel
			if r.TargetID > 0 {
				target = fmt.Sprintf("%s #%d", target, r.TargetID)
			}
			who := r.Username
			if who == "" {
				who = "系统"
			}
			cells = append(cells, []utils.CSVCell{txt(r.CreatedAt), txt(who), txt(r.ActionLabel), txt(target), txt(r.Detail), txt(r.IP)})
		}
		utils.WriteCSVCells(c, utils.ExportFilename("审计记录_"+time.Now().Format("20060102"), "csv"), cells)
	}
}

type auditCleanupRequest struct {
	Mode      string `json:"mode"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Days      int    `json:"days"`
	Keep      int    `json:"keep"`
	DryRun    bool   `json:"dry_run"`
}

type auditCleanupSpec struct {
	mode         string
	start        time.Time
	endExclusive time.Time
	cutoff       time.Time
	startLabel   string
	endLabel     string
	days         int
	keep         int
}

type auditCleanupPlan struct {
	totalBefore int64
	matched     int64
	thresholdID uint
}

const (
	auditCleanupMaxDays = 36500
	auditCleanupMaxKeep = 100000000
)

func parseAuditCleanupRequest(req auditCleanupRequest, now time.Time) (auditCleanupSpec, error) {
	spec := auditCleanupSpec{mode: strings.TrimSpace(req.Mode)}
	loc := now.Location()
	switch spec.mode {
	case "all":
		return spec, nil
	case "range":
		startRaw := strings.TrimSpace(req.StartDate)
		endRaw := strings.TrimSpace(req.EndDate)
		if startRaw == "" || endRaw == "" {
			return spec, errors.New("请选择开始日期和结束日期")
		}
		start, err := time.ParseInLocation("2006-01-02", startRaw, loc)
		if err != nil {
			return spec, errors.New("开始日期格式不正确，请使用 YYYY-MM-DD")
		}
		end, err := time.ParseInLocation("2006-01-02", endRaw, loc)
		if err != nil {
			return spec, errors.New("结束日期格式不正确，请使用 YYYY-MM-DD")
		}
		if end.Before(start) {
			return spec, errors.New("开始日期不能晚于结束日期")
		}
		spec.start = start
		spec.endExclusive = end.AddDate(0, 0, 1)
		spec.startLabel = start.Format("2006-01-02")
		spec.endLabel = end.Format("2006-01-02")
		return spec, nil
	case "keep_days":
		if req.Days < 1 || req.Days > auditCleanupMaxDays {
			return spec, errors.New("保留天数需为 1 到 36500 之间的整数")
		}
		spec.days = req.Days
		spec.cutoff = now.AddDate(0, 0, -req.Days)
		return spec, nil
	case "keep_count":
		if req.Keep < 0 || req.Keep > auditCleanupMaxKeep {
			return spec, errors.New("保留条数需为不小于 0 的整数")
		}
		spec.keep = req.Keep
		return spec, nil
	default:
		return spec, errors.New("不支持的清理方式")
	}
}

func (s auditCleanupSpec) deleteQuery(tx *gorm.DB, plan auditCleanupPlan) *gorm.DB {
	switch s.mode {
	case "all":
		return tx.Where("id > 0")
	case "range":
		return tx.Where("created_at >= ? AND created_at < ?", s.start, s.endExclusive)
	case "keep_days":
		return tx.Where("created_at < ?", s.cutoff)
	case "keep_count":
		if s.keep == 0 {
			return tx.Where("id > 0")
		}
		if plan.thresholdID == 0 {
			return tx.Where("id < 0")
		}
		return tx.Where("id < ?", plan.thresholdID)
	default:
		return tx.Where("id < 0")
	}
}

func (s auditCleanupSpec) detail(deleted int64) string {
	switch s.mode {
	case "all":
		return fmt.Sprintf("清空全部审计记录，删除 %d 条", deleted)
	case "range":
		return fmt.Sprintf("按时间段清理审计记录（%s 至 %s），删除 %d 条", s.startLabel, s.endLabel, deleted)
	case "keep_days":
		return fmt.Sprintf("保留最近 %d 天审计记录，删除 %d 条", s.days, deleted)
	case "keep_count":
		return fmt.Sprintf("保留最近 %d 条审计记录，删除 %d 条", s.keep, deleted)
	default:
		return fmt.Sprintf("清理审计记录，删除 %d 条", deleted)
	}
}

func buildAuditCleanupPlan(db *gorm.DB, spec auditCleanupSpec) (auditCleanupPlan, error) {
	var plan auditCleanupPlan
	if err := db.Model(&database.AuditLog{}).Count(&plan.totalBefore).Error; err != nil {
		return plan, err
	}
	switch spec.mode {
	case "all":
		plan.matched = plan.totalBefore
	case "range":
		if err := db.Model(&database.AuditLog{}).Where("created_at >= ? AND created_at < ?", spec.start, spec.endExclusive).Count(&plan.matched).Error; err != nil {
			return plan, err
		}
	case "keep_days":
		if err := db.Model(&database.AuditLog{}).Where("created_at < ?", spec.cutoff).Count(&plan.matched).Error; err != nil {
			return plan, err
		}
	case "keep_count":
		if spec.keep == 0 {
			plan.matched = plan.totalBefore
			break
		}
		if int64(spec.keep) >= plan.totalBefore {
			break
		}
		var ids []uint
		if err := db.Model(&database.AuditLog{}).Order("id DESC").Limit(spec.keep).Pluck("id", &ids).Error; err != nil {
			return plan, err
		}
		if len(ids) == 0 {
			plan.matched = plan.totalBefore
			break
		}
		plan.thresholdID = ids[len(ids)-1]
		if err := db.Model(&database.AuditLog{}).Where("id < ?", plan.thresholdID).Count(&plan.matched).Error; err != nil {
			return plan, err
		}
	}
	return plan, nil
}

// handleCleanupAuditLogs 清理审计记录：仅超级管理员可用，支持清空全部、按时间段、
// 保留最近 N 天、保留最近 N 条；清理动作本身会留一条审计记录。dry_run 仅统计不删除。
func handleCleanupAuditLogs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 无论预览还是真正清理，都由本处理器决定是否写审计；预览不写，避免统计请求污染审计记录。
		c.Set("audit_logged", true)
		if c.GetString("role") != "super" {
			response.ErrorForbidden(c, "只有超级管理员可以清理审计记录")
			return
		}
		var req auditCleanupRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数不正确，请检查清理方式与数值")
			return
		}
		now := time.Now()
		spec, err := parseAuditCleanupRequest(req, now)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}

		if req.DryRun {
			plan, err := buildAuditCleanupPlan(db, spec)
			if err != nil {
				response.ErrorInternal(c, "统计待清理审计记录失败，请重试")
				return
			}
			response.Success(c, gin.H{
				"mode":             spec.mode,
				"matched":          plan.matched,
				"total_before":     plan.totalBefore,
				"total_after":      plan.totalBefore - plan.matched,
				"cleanup_log_kept": plan.matched > 0,
				"dry_run":          true,
			})
			return
		}

		var totalBefore, totalAfter, deleted int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			plan, err := buildAuditCleanupPlan(tx, spec)
			if err != nil {
				return err
			}
			totalBefore = plan.totalBefore
			res := spec.deleteQuery(tx, plan).Delete(&database.AuditLog{})
			if res.Error != nil {
				return res.Error
			}
			deleted = res.RowsAffected
			if deleted > 0 {
				audit.Log(tx, c, "pointshub_audit_cleanup", "audit_log", 0, spec.detail(deleted))
			}
			return tx.Model(&database.AuditLog{}).Count(&totalAfter).Error
		}); err != nil {
			response.ErrorInternal(c, "清理审计记录失败，请重试")
			return
		}
		response.Success(c, gin.H{
			"mode":             spec.mode,
			"deleted":          deleted,
			"total_before":     totalBefore,
			"total_after":      totalAfter,
			"cleanup_log_kept": deleted > 0,
		})
	}
}
