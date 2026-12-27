package pointshub

import (
	"fmt"
	"strconv"
	"strings"
	"time"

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
