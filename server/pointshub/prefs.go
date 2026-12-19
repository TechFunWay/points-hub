package pointshub

import (
	"strings"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 外观偏好解析顺序：个人偏好（非空字段）→ 系统默认（system_configs，user_id=0）→ 内置默认。
// 个人留空或没有记录 = 继承系统配置；个人显式选择后存 pointshub_user_prefs，跟登录账号走。
const (
	prefScopeAdmin  = "admin"
	prefScopeMember = "member"

	prefDefaultDisplayMode = "auto"
	prefDefaultFontScale   = "1"
	prefDefaultBrandColor  = "ink"
)

// themePrefs 是三个外观字段的 JSON 形态（也是接口 system/personal/effective 的结构）。
// 个人侧空字符串表示继承。
type themePrefs struct {
	DisplayMode string `json:"display_mode"`
	FontScale   string `json:"font_scale"`
	BrandColor  string `json:"brand_color"`
}

func normalizeDisplayMode(v string) string {
	switch strings.TrimSpace(v) {
	case "auto", "light", "dark":
		return strings.TrimSpace(v)
	}
	return ""
}

func normalizeFontScale(v string) string {
	switch strings.TrimSpace(v) {
	case "1", "1.1", "1.2":
		return strings.TrimSpace(v)
	}
	return ""
}

func normalizeBrandColor(v string) string {
	switch strings.TrimSpace(v) {
	case "ink", "teal", "clay", "gold":
		return strings.TrimSpace(v)
	}
	return ""
}

// systemDisplayMode 等三个读取函数对脏数据容错：存了非法值也回落到内置默认，不把页面带崩。
func systemDisplayMode(db *gorm.DB) string {
	if v := normalizeDisplayMode(sysGet(db, sysKeyDisplayMode, prefDefaultDisplayMode)); v != "" {
		return v
	}
	return prefDefaultDisplayMode
}

func systemFontScale(db *gorm.DB) string {
	if v := normalizeFontScale(sysGet(db, sysKeyFontScale, prefDefaultFontScale)); v != "" {
		return v
	}
	return prefDefaultFontScale
}

func systemBrandColor(db *gorm.DB) string {
	if v := normalizeBrandColor(sysGet(db, sysKeyBrandColor, prefDefaultBrandColor)); v != "" {
		return v
	}
	return prefDefaultBrandColor
}

func systemThemePrefs(db *gorm.DB) themePrefs {
	return themePrefs{DisplayMode: systemDisplayMode(db), FontScale: systemFontScale(db), BrandColor: systemBrandColor(db)}
}

// requireAccount 只校验登录身份、不做权限格判定：尚未被授权的管理员（role=user）也能维护自己的外观偏好。
// 管理员令牌与成员令牌都认，但解析后分别落 prefScope/prefID，两类账号的偏好互不串号。
func requireAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if tok := sessionToken(c, adminCookieName); tok != "" {
			if uid, _, _, ver, err := auth.ParseToken(tok, jwtSecretOf(db)); err == nil && uid != 0 {
				var u database.User
				if err := db.First(&u, uid).Error; err == nil && u.Status == 1 && u.AuthVersion == ver {
					c.Set("prefScope", prefScopeAdmin)
					c.Set("prefID", u.ID)
					c.Next()
					return
				}
			}
		}
		if tok := sessionToken(c, memberCookieName); tok != "" {
			if claims, err := parseMemberToken(db, tok); err == nil {
				var m Member
				if err := db.First(&m, claims.Mid).Error; err == nil && m.Status == "active" {
					c.Set("prefScope", prefScopeMember)
					c.Set("prefID", m.ID)
					c.Next()
					return
				}
			}
		}
		response.ErrorUnauthorized(c, "请先登录")
		c.Abort()
	}
}

func prefsPrincipal(c *gin.Context) (string, uint) {
	return c.GetString("prefScope"), c.GetUint("prefID")
}

func loadUserPref(db *gorm.DB, scope string, id uint) (UserPref, bool) {
	var row UserPref
	if err := db.Where("scope = ? AND principal_id = ?", scope, id).First(&row).Error; err != nil {
		return UserPref{}, false
	}
	return row, true
}

func personalThemePrefs(row UserPref, ok bool) themePrefs {
	if !ok {
		return themePrefs{}
	}
	return themePrefs{DisplayMode: row.DisplayMode, FontScale: row.FontScale, BrandColor: row.BrandColor}
}

// effectiveThemePrefs 逐字段回落：个人非空取个人，否则取系统默认。
func effectiveThemePrefs(personal, system themePrefs) themePrefs {
	eff := system
	if personal.DisplayMode != "" {
		eff.DisplayMode = personal.DisplayMode
	}
	if personal.FontScale != "" {
		eff.FontScale = personal.FontScale
	}
	if personal.BrandColor != "" {
		eff.BrandColor = personal.BrandColor
	}
	return eff
}

func prefsView(db *gorm.DB, scope string, id uint) gin.H {
	system := systemThemePrefs(db)
	row, ok := loadUserPref(db, scope, id)
	personal := personalThemePrefs(row, ok)
	return gin.H{
		"scope":        scope,
		"system":       system,
		"personal":     personal,
		"has_personal": ok && (personal.DisplayMode != "" || personal.FontScale != "" || personal.BrandColor != ""),
		"effective":    effectiveThemePrefs(personal, system),
	}
}

func handleGetPrefs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		scope, id := prefsPrincipal(c)
		response.Success(c, prefsView(db, scope, id))
	}
}

// handlePutPrefs 只修改请求里出现的字段：未出现的保持原值；传空字符串表示清除该项、恢复继承系统配置。
func handlePutPrefs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			DisplayMode *string `json:"display_mode"`
			FontScale   *string `json:"font_scale"`
			BrandColor  *string `json:"brand_color"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || (req.DisplayMode == nil && req.FontScale == nil && req.BrandColor == nil) {
			response.ErrorBadRequest(c, "没有要保存的外观偏好")
			return
		}
		scope, id := prefsPrincipal(c)
		row, ok := loadUserPref(db, scope, id)
		if !ok {
			row = UserPref{Scope: scope, PrincipalID: id}
		}
		if req.DisplayMode != nil {
			v := normalizeDisplayMode(*req.DisplayMode)
			if *req.DisplayMode != "" && v == "" {
				response.ErrorBadRequest(c, "显示模式只能是 auto、light 或 dark，留空表示继承系统配置")
				return
			}
			row.DisplayMode = v
		}
		if req.FontScale != nil {
			v := normalizeFontScale(*req.FontScale)
			if *req.FontScale != "" && v == "" {
				response.ErrorBadRequest(c, "界面字号只能是 1、1.1 或 1.2，留空表示继承系统配置")
				return
			}
			row.FontScale = v
		}
		if req.BrandColor != nil {
			v := normalizeBrandColor(*req.BrandColor)
			if *req.BrandColor != "" && v == "" {
				response.ErrorBadRequest(c, "品牌主题色只能是 ink、teal、clay 或 gold，留空表示继承系统配置")
				return
			}
			row.BrandColor = v
		}
		if row.DisplayMode == "" && row.FontScale == "" && row.BrandColor == "" {
			// 三项都回到继承：删掉个人行，不留空记录。
			if ok {
				if err := db.Where("scope = ? AND principal_id = ?", scope, id).Delete(&UserPref{}).Error; err != nil {
					response.ErrorInternal(c, "保存外观偏好失败")
					return
				}
			}
			response.Success(c, prefsView(db, scope, id))
			return
		}
		if !ok {
			if err := db.Create(&row).Error; err != nil {
				response.ErrorInternal(c, "保存外观偏好失败")
				return
			}
		} else if err := db.Save(&row).Error; err != nil {
			response.ErrorInternal(c, "保存外观偏好失败")
			return
		}
		response.Success(c, prefsView(db, scope, id))
	}
}

func handleDeletePrefs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		scope, id := prefsPrincipal(c)
		if err := db.Where("scope = ? AND principal_id = ?", scope, id).Delete(&UserPref{}).Error; err != nil {
			response.ErrorInternal(c, "重置外观偏好失败")
			return
		}
		response.Success(c, prefsView(db, scope, id))
	}
}
