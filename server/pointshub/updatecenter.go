package pointshub

// 系统升级（2026-12-16 用户需求）：
// - 所有管理员都能看到版本 / 是否有新版本 / 更新日志 / 下载链接（只读）；
// - 只有超级管理员能触发一键更新（后台硬校验，普通管理员 403）；
// - 普通成员根本看不到更新入口（管理端 Shell 才挂 UI，管理接口也过不了鉴权）；
// - 更新逻辑复用从租房管理移植的 selfupdate（飞牛 .fpk / 直连与 Docker 的 tar.gz），
//   下载、校验、替换、重启都沿用同一套安全流程。

import (
	"runtime"

	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/version"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"points-hub/server/selfupdate"
)

// handleUpdateCenter 聚合版本检查、自更新阶段与发行版信息。
// force=1 时清掉 24 小时缓存再查，供「检查更新」按钮使用。
func updateCenterView(c *gin.Context, db *gorm.DB, force bool) gin.H {
	if force {
		selfupdate.InvalidateCache()
	}
	info := selfupdate.Check(version.Version)
	out := gin.H{
		"current":      info.Current,
		"has_update":   info.HasUpdate,
		"latest":       info.Latest,
		"name":         info.Name,
		"notes":        info.Notes,
		"download_url": info.DownloadURL,
		"source":       info.Source,
		"gitee_url":    info.GiteeURL,
		"github_url":   info.GitHubURL,
		"fpk_assets":   info.FpkAssets,
		"fnos_install": info.FnOSInstall,
		"device_type":  config.C.DeviceType,
		"goos":         runtime.GOOS,
		"goarch":       runtime.GOARCH,
		// 只有超级管理员能点更新；普通管理员能看状态但不能执行。
		"can_apply": c.GetString("role") == "super",
		"apply":     selfupdate.ApplyStatus(),
	}
	if info.Latest == "" {
		out["latest_error"] = "检查更新失败：请检查网络，或稍后再试"
	}
	return out
}

func handleUpdateCenter(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		response.Success(c, updateCenterView(c, db, c.Query("force") == "1"))
	}
}

// handleUpdateCenterCheck 是「重新检查」按钮的强制刷新入口，不吃 24 小时缓存。
func handleUpdateCenterCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		response.Success(c, updateCenterView(c, db, true))
	}
}

// requireSuperAdmin 必须挂在 requireAdmin 之后（后者会把 c.role 设为 super / admin）。
func requireUpdateSuperAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != "super" {
			response.ErrorForbidden(c, "只有超级管理员可以执行系统更新")
			c.Abort()
			return
		}
		c.Next()
	}
}

// registerUpdateCenterRoutes 挂「版本与更新」读接口与超级管理员专属的更新执行接口。
func registerUpdateCenterRoutes(admin *gin.RouterGroup, db *gorm.DB) {
	admin.GET("/update/status", requireAdmin(db, ""), handleUpdateCenter(db))
	admin.POST("/update/check", requireAdmin(db, ""), handleUpdateCenterCheck(db))
	super := admin.Group("", requireAdmin(db, ""), requireUpdateSuperAdmin())
	selfupdate.RegisterApplyRoutes(super)
}
