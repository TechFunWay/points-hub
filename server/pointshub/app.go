package pointshub

import (
	"github.com/TechFunWay/fungo/core/apps"
	"github.com/TechFunWay/fungo/core/backup"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// init 是本应用与底座的全部接线：注册模型、注册业务配置默认值（见 configs.go）、注册路由。
//
// 三条信任域（详见 docs/quality-points-detail-design.md 第六节）：
//   - 公开面：成员登录、模板元信息（无积分数据）；
//   - 成员面：Setup 挂 requireMember 自定义中间件（成员不是底座 user，不能进 SetupAuth）；
//   - 管理面：挂 SetupAuth（已登录，无公开面限流），再由 requireAdmin 做
//     「超管或应用内受限管理员」的权限格校验——底座 SetupAdmin 只认唯一超管，
//     装不下「按需勾选权限的管理员」。
func init() {
	database.RegisterModels(&Member{}, &Ledger{}, &Reward{}, &RewardStockLog{}, &Redemption{}, &CredentialAttempt{}, &AdminProfile{}, &CustomTemplate{}, &LoginCaptcha{}, &UserPref{})

	apps.Register(apps.App{
		Name:        "pointshub",
		DisplayName: "积分管家",
		RoutePrefix: "/pointshub",
		NavPosition: 100,
		Summary:     "通用积分与激励平台：成员积分、质量奖惩、礼品兑换（模板见 docs/quality-points-templates.md）",
		Events: []apps.EventSpec{
			{Topic: "pointshub.ledger.added", Publish: true, Description: "一笔积分流水入账"},
		},
		Migrate: func(db *gorm.DB) error {
			if err := businessconfig.Migrate(db); err != nil {
				return err
			}
			// 自助注册只服务于「第一次注册的用户成为超级管理员」：之后管理员一律
			// 由超级管理员在后台创建，第二个起的自助注册直接关闭。
			// 只在从未初始化过时给默认值 false；之后由「系统配置 → 是否允许注册」管理，
			// 不能每次启动都覆盖回 false（那样开关永远打不开）。
			if v := sysGet(db, "allow_register", ""); v != "true" && v != "false" {
				if err := sysSet(db, "allow_register", "false"); err != nil {
					return err
				}
			}
			// 系统升级由本应用「版本与更新」手动触发；关掉底座自更新的飞牛定时自动应用，
			// 避免管理员还没点更新就被后台悄悄替换（用户 2026-12-16 口径）。
			if err := sysSet(db, "auto_update_enabled", "false"); err != nil {
				return err
			}
			// 旧版按飞牛管理员身份直接给 role=admin 的账号没有唯一槽位，是「假超管」，
			// 会给系统留出多个超管：一律降为普通用户（唯一超管只认 super_admin_slot）。
			if err := db.Model(&database.User{}).Where("role = ? AND super_admin_slot IS NULL", "admin").Update("role", "user").Error; err != nil {
				return err
			}
			// 备份与恢复改为仅超级管理员专属后，清理旧管理员资料里残留的 backup.manage。
			if err := stripRetiredAdminPerms(db); err != nil {
				return err
			}
			// 升级前已有库存的礼品补一条期初记录，保证明细从启用时刻起可对账。
			if err := backfillStockLogs(db); err != nil {
				return err
			}
			// 升级前待处理的兑换单补发兑换码令牌（新提交的在提交时已生成）。
			return backfillRedemptionQrTokens(db)
		},
		Setup:      setupPublicRoutes,
		SetupAuth:  setupAppAdminRoutes,
		SetupAdmin: setupNoopAdminRoutes,
	})
}

// setupNoopAdminRoutes 管理面全部挂在应用自管守卫下（见 setupAppAdminRoutes），
// 这里不重复注册，避免同一路径两套权限模型。
func setupNoopAdminRoutes(admin *gin.RouterGroup, db *gorm.DB) {
	_ = admin
	_ = db
}

// setupPublicRoutes 公开面 + 成员面（成员令牌由 requireMember 自行校验）。
func setupPublicRoutes(public *gin.RouterGroup, db *gorm.DB) {
	public.GET("/pointshub/captcha", handleCaptcha(db))
	public.POST("/pointshub/auth/login", handleUnifiedLogin(db))
	// 管理员忘记密码：凭账号取三组安全问题文本，三组答案全对才可重置新密码。
	public.POST("/pointshub/auth/forgot/questions", handleForgotQuestions(db))
	public.POST("/pointshub/auth/forgot/reset", handleForgotReset(db))
	public.POST("/pointshub/member/login", handleMemberLogin(db))
	// 成员端飞牛授权登录：网关入口才有 X-Trim-* 身份（直连入口被剥离，调用必 401）。
	// 未绑定且不带账号密码时，自动落一条只含飞牛 id 的成员记录直接进（跳过建号）。
	public.POST("/pointshub/member/fnos-login", handleMemberFnOSLogin(db))
	public.POST("/pointshub/auth/fnos-state", handleFnOSLoginState(db))
	public.GET("/pointshub/public/template", handlePublicTemplate(db))
	// 排行榜大屏：只读、凭令牌访问，无需登录；令牌由管理端「大屏展示」入口生成。
	public.GET("/pointshub/public/bigscreen", handlePublicBigScreen(db))
	// 账号级外观偏好：管理员（含尚未授权、无后台权限的账号）与成员都可读写自己的偏好；
	// 未设置的字段继承系统默认值，见 prefs.go。
	public.GET("/pointshub/account/prefs", requireAccount(db), handleGetPrefs(db))
	public.PUT("/pointshub/account/prefs", requireAccount(db), handlePutPrefs(db))
	public.DELETE("/pointshub/account/prefs", requireAccount(db), handleDeletePrefs(db))
	// 退出登录：清网关域的会话 Cookie（幂等，会话已失效也必须成功）。
	// 必须两个入口都挂——Cookie 不分端口，从直连端口退出也要把网关域那份一起清掉。
	public.POST("/pointshub/auth/logout", handleAuthLogout())

	me := public.Group("/pointshub/me", requireMember(db))
	me.GET("", handleMe(db))
	me.GET("/account", handleMyAccount(db))
	me.PUT("/account", handleMyAccount(db))
	me.GET("/code", handleMyCode(db))
	me.GET("/ledger", handleMyLedger(db))
	me.GET("/rewards", handleMyRewards(db))
	me.POST("/redemptions", handleApplyRedemption(db))
	me.GET("/redemptions", handleMyRedemptions(db))
	me.POST("/donate/support", handleDonateSupport(db))
}

// setupAppAdminRoutes 管理面：已登录组 + 本应用权限格（逐条挂 requireAdmin）。
func setupAppAdminRoutes(api *gin.RouterGroup, db *gorm.DB) {
	admin := api.Group("/pointshub/admin")

	admin.GET("/overview", requireAdmin(db, ""), handleOverview(db))
	admin.GET("/leaderboard", requireAdmin(db, "member.view"), handleLeaderboard(db))
	admin.GET("/bigscreen-link", requireAdmin(db, "member.view"), handleBigScreenLink(db))
	admin.GET("/system-configs", requireAdmin(db, ""), handleSystemConfigs(db))
	admin.GET("/profile", requireAdmin(db, ""), handleAdminProfile(db))
	admin.PUT("/profile/password", requireAdmin(db, ""), handleAdminPassword(db))
	admin.PUT("/profile/account", requireAdmin(db, ""), handleAdminProfileAccount(db))
	admin.PUT("/profile/security", requireAdmin(db, ""), handleAdminSecurity(db))
	admin.GET("/entry-code", requireAdmin(db, "member.view"), handleEntryCode(db))
	admin.POST("/donate/support", requireAdmin(db, ""), handleDonateSupport(db))
	registerUpdateCenterRoutes(admin, db)

	view := admin.Group("", requireAdmin(db, "member.view"))
	view.GET("/members", handleListMembers(db))
	view.GET("/members/:id/ledger", handleMemberLedger(db))
	view.GET("/members/:id/qrcode", handleMemberQRCode(db))
	view.GET("/ledger", handleListLedger(db))
	view.GET("/export/members", handleExportMembers(db))
	view.GET("/export/ledger", handleExportLedger(db))

	edit := admin.Group("", requireAdmin(db, "member.edit"))
	edit.POST("/members", handleCreateMember(db))
	edit.POST("/members/import", handleImportMembers(db))
	edit.PATCH("/members/:id", handleUpdateMember(db))
	edit.POST("/members/:id/reset-credential", handleResetCredential(db))
	edit.POST("/members/:id/password", handleSetPassword(db))
	edit.DELETE("/members/:id", handleDeleteMember(db))

	write := admin.Group("", requireAdmin(db, "ledger.write"))
	write.POST("/ledger", handleCreateLedger(db))
	write.DELETE("/ledger/:id", handleUndoLedger(db))
	write.POST("/ledger/batch", handleBatchCreateLedger(db))
	write.POST("/ledger/scan", handleScanLedger(db))
	write.POST("/ledger/import", handleImportLedger(db))

	reward := admin.Group("", requireAdmin(db, "reward.manage"))
	reward.GET("/rewards", handleListRewards(db))
	reward.GET("/rewards/:id", handleRewardDetail(db))
	reward.POST("/rewards", handleCreateReward(db))
	reward.PUT("/rewards/:id", handleUpdateReward(db))
	reward.DELETE("/rewards/:id", handleDeleteReward(db))
	reward.POST("/rewards/:id/stock-adjust", handleStockAdjust(db))
	reward.POST("/uploads", handleAdminUpload())

	review := admin.Group("", requireAdmin(db, "redemption.review"))
	review.GET("/redemptions", handleListRedemptions(db))
	review.POST("/redemptions/scan", handleScanRedemption(db))
	review.POST("/redemptions/:id/approve", handleApproveRedemption(db))
	review.POST("/redemptions/:id/reject", handleRejectRedemption(db))
	review.GET("/export/redemptions", handleExportRedemptions(db))

	cfg := admin.Group("", requireAdmin(db, "config.edit"))
	cfg.GET("/templates", handleListTemplates(db))
	cfg.POST("/templates/import", handleImportTemplate(db))
	cfg.PUT("/business-configs", handleAdminBusinessConfigs(db))

	sys := admin.Group("", requireAdmin(db, "system.manage"))
	sys.PUT("/system-configs", handleSystemConfigsUpdate(db))
	sys.GET("/users", handleAdminUsers(db))
	sys.POST("/users", handleCreateAdminUser(db))
	sys.PATCH("/users/:id", handleUpdateAdminUser(db))
	sys.DELETE("/users/:id", handleDeleteAdminUser(db))
	sys.POST("/users/:id/reset-password", handleResetAdminPassword(db))
	sys.GET("/migrate/drivers", handleMigrateDrivers(db))
	sys.POST("/migrate/plan", handleMigratePlan(db))
	sys.POST("/migrate/run", handleMigrateRun(db))

	// 审计记录：默认仅超级管理员可看；普通管理员需超管在权限里勾选「查看审计记录」（audit.view）。
	auditLogs := admin.Group("", requireAdmin(db, "audit.view"))
	auditLogs.GET("/audit-logs", handleAuditLogs(db))
	auditLogs.GET("/audit-logs/export", handleExportAuditLogs(db))
	auditLogs.POST("/audit-logs/cleanup", handleCleanupAuditLogs(db))

	// 备份恢复：复用底座同一批处理器（含整目录数据包与上传恢复），
	// 仅超级管理员可用；其他管理员即使旧数据里残留 backup.manage 也一律拒绝。
	bk := admin.Group("", requireAdmin(db, ""), requireBackupSuperAdmin)
	backup.RegisterSpaceRoutes(bk, db, config.C.DataDir)
	// 备份目录可选择：默认 <data-dir>/backups，飞牛只从应用授权目录 / 共享目录里选。
	// 路径特意放 /backup-dir（不在 /backups/:name 的通配层下），避开 gin 路由冲突。
	bk.GET("/backup-dir", handleGetBackupDir(db))
	bk.PUT("/backup-dir", handlePutBackupDir(db))
}
