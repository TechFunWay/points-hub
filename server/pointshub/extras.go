package pointshub

import (
	"errors"
	"github.com/TechFunWay/fungo/core/audit"
	"net"
	"strconv"
	"strings"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/dbdriver"
	"github.com/TechFunWay/fungo/core/migrate"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/stats"
	"github.com/TechFunWay/fungo/core/upload"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// publicBaseURL 拼给二维码 / 复制链接用的绝对地址。
//
// 直连端口访问：用当前请求的协议与 Host（含端口）。
// 飞牛网关访问：改用「当前 Host 的主机名 + 应用自己的监听端口」的原生直连地址，
// 不带 /app/<应用> 的网关前缀。网关地址只在飞牛统一入口域里有效，扫码的人
// 在别的网络或直接拿手机相机打不开；应用自己的 89xx 端口在局域网里一直是通的。
func publicBaseURL(c *gin.Context) string {
	host := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if host == "" {
		host = c.Request.Host
	}
	if i := strings.Index(host, ","); i >= 0 {
		host = strings.TrimSpace(host[:i])
	}
	prefix := strings.TrimSuffix(config.C.GatewayPrefix, "/")
	if prefix != "" && strings.HasPrefix(c.Request.URL.Path, prefix+"/") {
		hostname := host
		if h, _, err := net.SplitHostPort(host); err == nil {
			hostname = h
		} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			hostname = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
		}
		return "http://" + net.JoinHostPort(hostname, strconv.Itoa(config.C.Port))
	}
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + host
}

// handleMyCode 成员个人码：查询码 + 扫即识别链接。令牌本身不下发给其它成员。
func handleMyCode(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		if m == nil {
			response.ErrorUnauthorized(c, "请先查询身份")
			return
		}
		response.Success(c, gin.H{
			"credential": m.Credential,
			"url":        publicBaseURL(c) + "/#/s/" + m.PersonalToken,
			"mode":       businessconfig.String(db, "credential_mode"),
		})
	}
}

// handleMemberQRCode 管理端查看某个成员的二维码与查询码（打印工牌用）。
func handleMemberQRCode(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		response.Success(c, gin.H{
			"id": m.ID, "code": m.Code, "name": m.Name, "group_name": m.GroupName,
			"status": m.Status, "credential": m.Credential,
			"url":  publicBaseURL(c) + "/#/s/" + m.PersonalToken,
			"mode": businessconfig.String(db, "credential_mode"),
		})
	}
}

// handleEntryCode 统一入口码：只有「统一码+查询码」才存在统一入口码；
// 个人唯一码按人发码、不发统一码，不发入口码模式下压根不提供。
func handleEntryCode(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		mode := businessconfig.String(db, "credential_mode")
		if mode == "" {
			mode = "query_code"
		}
		if mode != "query_code" {
			msg := "当前「轻入口方式」为个人唯一码，请打印每位成员的个人码"
			if mode == "account_password" {
				msg = "当前「轻入口方式」为不发入口码，如需统一入口码请先在业务配置中改为统一码+查询码"
			}
			response.ErrorForbidden(c, msg)
			return
		}
		response.Success(c, gin.H{
			"url":   publicBaseURL(c) + "/#/q",
			"mode":  mode,
			"terms": businessconfig.JSON(db, "terms"),
		})
	}
}

// handleDonateSupport 赞赏「已支持」匿名计数：复用底座 stats.SendDonate，
// 管理端与成员端各挂一条已登录路由（成员令牌不是底座 user，不能走底座 /api/donate/support）。
// 统计被管理员关闭或启动参数关闭时本来就不该发计数，这不是用户点「已支持」失败，
// 回成功让前端照常收起弹窗、保留本地已支持标记。
func handleDonateSupport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Amount float64 `json:"amount"`
		}
		_ = c.ShouldBindJSON(&body)
		if !stats.Enabled(db) {
			response.Success(c, gin.H{"ok": true, "reported": false})
			return
		}
		if !stats.SendDonate(body.Amount) {
			response.ErrorInternal(c, "支持计数发送失败，请稍后再试")
			return
		}
		response.Success(c, gin.H{"ok": true, "reported": true})
	}
}

// 权益图片上传限制：手机原图常见 3–15MB，上限放到 20MB 并在服务端自动压缩；
// 前端会先压一遍，服务端兜底保证任意入口上传的大图都被缩到合理尺寸。
const (
	rewardImageUploadMaxBytes = 20 << 20
	rewardImageCompressEdge   = 2048
	rewardImageCompressQual   = 82
)

func rewardUploadOptions() upload.Options {
	return upload.Options{
		MaxSize:       rewardImageUploadMaxBytes,
		Profile:       upload.ProfileImage,
		ImageCompress: true,
		ImageQuality:  rewardImageCompressQual,
		ImageMaxEdge:  rewardImageCompressEdge,
	}
}

func rewardUploadHandler(uploadDir string) gin.HandlerFunc {
	return upload.HandleFileUpload(uploadDir, rewardUploadOptions())
}

// handleAdminUpload 权益图片上传：收 20MB 内的 JPEG/PNG/GIF/WebP，自动压缩大图后返回 /uploads/... 相对地址。
func handleAdminUpload() gin.HandlerFunc {
	return rewardUploadHandler(config.C.UploadDir)
}

// ---- 跨库迁移（管理端界面版） ----

var driverNotes = map[string]string{
	"sqlite":   "单文件，零运维；适合单机与飞牛 NAS",
	"mysql":    "需要可用的 MySQL 8 实例与空库",
	"postgres": "需要可用的 PostgreSQL 14+ 实例与空库",
}

func handleMigrateDrivers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		current := ""
		if db.Dialector != nil {
			current = db.Dialector.Name()
		}
		items := make([]gin.H, 0, 3)
		for _, name := range dbdriver.Names() {
			label := name
			switch name {
			case "sqlite":
				label = "SQLite（文件型）"
			case "mysql":
				label = "MySQL 8"
			case "postgres":
				label = "PostgreSQL 14+"
			}
			note := driverNotes[name]
			if name == current {
				label += "（当前）"
			}
			items = append(items, gin.H{"key": name, "name": label, "note": note})
		}
		response.Success(c, gin.H{"current": current, "items": items})
	}
}

// openMigrateTarget 打开目标库；DSN 只在本次请求内存里使用，不回显、不落库、不写日志。
func openMigrateTarget(driver, dsn string) (*gorm.DB, string) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver == "" || driver == "sqlite" {
		return nil, "请选择目标驱动（MySQL 或 PostgreSQL）"
	}
	if strings.TrimSpace(dsn) == "" {
		return nil, "请填写连接串"
	}
	dst, err := dbdriver.Open(driver, dbdriver.Options{DSN: dsn})
	if err != nil {
		if errors.Is(err, dbdriver.ErrNotRegistered) {
			return nil, "本构建未包含该驱动，无法迁移到 " + driver
		}
		return nil, "连接目标库失败，请检查连接串与网络"
	}
	return dst, ""
}

func closeMigrateTarget(dst *gorm.DB) {
	if dst == nil {
		return
	}
	if sqlDB, err := dst.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

func migrateActionLabel(action string) string {
	switch action {
	case migrate.ActionCopy:
		return "复制数据"
	case migrate.ActionCreate:
		return "建表并复制"
	case migrate.ActionSkipEmpty:
		return "源表为空，跳过"
	case migrate.ActionSkipNone:
		return "两边都空，跳过"
	case migrate.ActionBlocked:
		return "拒绝：目标非空"
	case migrate.ActionMissingTable:
		return "拒绝：目标缺表"
	case migrate.ActionDone:
		return "已复制"
	case migrate.ActionFailed:
		return "失败"
	}
	return action
}

func migrateOwnerLabel(owner string) string {
	switch owner {
	case "":
		return "未登记"
	case "app":
		return "应用"
	case "core":
		return "底座"
	}
	return owner
}

func migratePlanView(p *migrate.Plan) gin.H {
	tables := make([]gin.H, 0, len(p.Tables))
	for _, t := range p.Tables {
		blocker := ""
		if t.Action == migrate.ActionBlocked || t.Action == migrate.ActionMissingTable {
			blocker = t.Note
		}
		tables = append(tables, gin.H{
			"name": t.Table, "owner": migrateOwnerLabel(t.Owner), "rows": t.SourceRows,
			"action": migrateActionLabel(t.Action), "blocker": blocker,
		})
	}
	warnings := p.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return gin.H{"target": p.TargetDriver, "tables": tables, "warnings": warnings}
}

func handleMigratePlan(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Driver string `json:"driver"`
			DSN    string `json:"dsn"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if strings.EqualFold(strings.TrimSpace(req.Driver), db.Dialector.Name()) {
			response.ErrorBadRequest(c, "当前已在使用的驱动无需迁移")
			return
		}
		dst, msg := openMigrateTarget(req.Driver, req.DSN)
		if dst == nil {
			response.ErrorBadRequest(c, msg)
			return
		}
		defer closeMigrateTarget(dst)
		plan, err := migrate.BuildPlan(db, dst, migrate.Options{Prepare: true})
		if err != nil {
			response.ErrorBadRequest(c, "读取迁移计划失败，请确认目标库可用且为空库")
			return
		}
		view := migratePlanView(plan)
		warnings := view["warnings"].([]string)
		warnings = append(warnings, "迁移期间请停止写入，保证源库快照一致")
		view["warnings"] = warnings
		response.Success(c, view)
	}
}

func handleMigrateRun(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Driver  string `json:"driver"`
			DSN     string `json:"dsn"`
			Confirm string `json:"confirm"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if strings.TrimSpace(req.Confirm) != "MIGRATE" {
			response.ErrorBadRequest(c, "请输入确认词 MIGRATE")
			return
		}
		dst, msg := openMigrateTarget(req.Driver, req.DSN)
		if dst == nil {
			response.ErrorBadRequest(c, msg)
			return
		}
		defer closeMigrateTarget(dst)
		plan, err := migrate.Run(db, dst, migrate.Options{Prepare: true})
		if err != nil {
			if plan != nil {
				response.ErrorBadRequest(c, "迁移中止："+migrateRunFailure(plan))
				return
			}
			response.ErrorBadRequest(c, "迁移失败，请检查连接串与目标库状态")
			return
		}
		results := make([]gin.H, 0, len(plan.Tables))
		for _, t := range plan.Tables {
			status := "ok"
			if t.Action == migrate.ActionFailed {
				status = "failed"
			}
			message := migrateActionLabel(t.Action)
			if t.Note != "" && t.Action == migrate.ActionFailed {
				message = t.Note
			}
			results = append(results, gin.H{"table": t.Table, "rows": t.Copied, "status": status, "message": message})
		}
		audit.Log(db, c, "pointshub_migrate_run", "system", 0, "执行数据库迁移到 "+plan.TargetDriver)
		response.Success(c, gin.H{
			"target":           plan.TargetDriver,
			"results":          results,
			"restart_required": true,
			"restart_hint":     "迁移完成：把启动参数的 -db-driver 改为 " + req.Driver + "、-db-dsn 改为目标连接串，重启后生效。",
		})
	}
}

// migrateRunFailure 从计划里找出第一张失败/被挡下的表，给用户一句能行动的话。
func migrateRunFailure(p *migrate.Plan) string {
	for _, t := range p.Tables {
		if t.Action == migrate.ActionFailed {
			return "表 " + t.Table + "：" + t.Note
		}
		if t.Action == migrate.ActionBlocked || t.Action == migrate.ActionMissingTable {
			return "表 " + t.Table + "：" + t.Note
		}
	}
	return "执行未完成，请重试"
}
