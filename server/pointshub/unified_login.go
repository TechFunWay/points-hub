package pointshub

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handleUnifiedLogin 统一登录：同一个入口，按账号自动判定角色。
// 先按管理员账号校验（底座 user），失败再按成员编号+密码校验；
// 成功后返回 role 与跳转目标，前端据此进管理后台或成员端。
func handleUnifiedLogin(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Account     string      `json:"account"`
			Password    string      `json:"password"`
			CaptchaID   interface{} `json:"captcha_id"`
			CaptchaCode string      `json:"captcha_code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		account := strings.TrimSpace(req.Account)
		if account == "" || req.Password == "" {
			response.ErrorBadRequest(c, "请输入账号与密码")
			return
		}
		if msg := verifyCaptcha(db, parseCaptchaID(req.CaptchaID), req.CaptchaCode, true); msg != "" {
			response.Error(c, 422, CodeCaptchaInvalid, msg)
			return
		}
		key := attemptKey(c, "login|"+account)
		if until, locked := lockedUntil(db, key); locked {
			minutes := int(until.Sub(nowUTC()).Minutes()) + 1
			response.Error(c, 429, CodeMemberLocked, "失败次数过多，请 "+itoa(minutes)+" 分钟后再试")
			return
		}

		// 1) 管理员：走底座账号体系，成功即为管理后台。
		adminRes, adminErr := user.Login(db, account, req.Password, "", jwtSecretOf(db))
		if adminErr == nil {
			var u database.User
			_ = db.Where("username = ?", user.NormalizeUsername(account)).First(&u).Error
			// 底座里可能有本应用之外的普通账号：没有超管角色又没有管理员资料时，
			// 不允许进后台，避免「能登录但每个接口都 403」的半残状态。
			if u.ID == 0 || (u.Role != "admin" && !hasAdminProfile(db, u.ID)) {
				if locked, minutes := noteFail(db, key); locked {
					response.Error(c, 429, CodeMemberLocked, "失败次数过多，已锁定 "+itoa(minutes)+" 分钟")
					return
				}
				response.Error(c, 401, CodeMemberBadCred, "该账号没有后台权限")
				return
			}
			clearFails(db, key)
			role := "admin"
			hours := adminSessionHours(db)
			token, _ := adminRes["token"].(string)
			if t, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), time.Duration(hours)*time.Hour); err == nil {
				token = t
			}
			markAdminLogin(db, u.ID)
			// 管理员在网关域登录成功同样要种会话 Cookie，否则后台每个接口都回不去。
			issueSessionCookie(c, adminCookieName, token, time.Duration(hours)*time.Hour)
			name := adminDisplayName(db, &u)
			response.Success(c, gin.H{"role": role, "kind": "admin", "token": token, "name": name, "redirect": "/a/overview"})
			return
		}

		// 2) 成员：编号 + 密码。查询码模式下不允许从这里进（前端应走查询页）。
		loginMode := businessconfig.String(db, "member_login_mode")
		if loginMode == "" {
			loginMode = "account_password"
		}
		if loginMode != "query_code" {
			var m Member
			if err := db.Where("code = ? AND status = ?", account, "active").First(&m).Error; err == nil && m.PasswordHash != "" && auth.VerifyPassword(m.PasswordHash, req.Password) {
				clearFails(db, key)
				ttl := businessconfig.Int(db, "member_session_hours")
				if ttl < 1 {
					ttl = 8
				}
				tok, err := issueMemberToken(db, &m, ttl)
				if err != nil {
					response.ErrorInternal(c, "登录失败，请稍后重试")
					return
				}
				issueSessionCookie(c, memberCookieName, tok, time.Duration(ttl)*time.Hour)
				response.Success(c, gin.H{"role": "member", "kind": "member", "token": tok, "name": m.Name, "redirect": "/m", "member": memberView(&m, balanceOf(db, m.ID))})
				return
			}
		}

		if locked, minutes := noteFail(db, key); locked {
			response.Error(c, 429, CodeMemberLocked, "失败次数过多，已锁定 "+itoa(minutes)+" 分钟")
			return
		}
		_ = adminErr
		response.Error(c, 401, CodeMemberBadCred, "账号或密码错误")
	}
}

// adminSessionHours 管理员登录有效期（系统配置，默认 12 小时）。
func adminSessionHours(db *gorm.DB) int {
	n := sysInt(db, "admin_session_hours", 12)
	if n < 1 {
		n = 12
	}
	if n > 720 {
		n = 720
	}
	return n
}

// adminDisplayName 管理员展示名：优先个人中心里维护的姓名，没有就回落账号。
func adminDisplayName(db *gorm.DB, u *database.User) string {
	if u == nil || u.ID == 0 {
		return "管理员"
	}
	var p AdminProfile
	if err := db.Where("user_id = ?", u.ID).First(&p).Error; err == nil && strings.TrimSpace(p.Name) != "" {
		return p.Name
	}
	if u.Role == "admin" {
		return "超级管理员"
	}
	return u.Username
}

// markAdminLogin 记录最后登录时间（个人中心展示用），失败不影响登录。
func markAdminLogin(db *gorm.DB, userID uint) {
	now := time.Now()
	var p AdminProfile
	if err := db.Where("user_id = ?", userID).First(&p).Error; err != nil {
		_ = db.Create(&AdminProfile{UserID: userID, Name: "", PermsJSON: "[]", LastLoginAt: &now}).Error
		return
	}
	_ = db.Model(&AdminProfile{}).Where("user_id = ?", userID).Update("last_login_at", now).Error
}

// ensureProfile 首次访问时补一行管理员资料，避免个人中心因缺行 500。
func ensureProfile(db *gorm.DB, u *database.User) AdminProfile {
	var p AdminProfile
	if err := db.Where("user_id = ?", u.ID).First(&p).Error; err == nil {
		return p
	}
	p = AdminProfile{UserID: u.ID, Name: defaultAdminName(u), PermsJSON: "[]"}
	_ = db.Create(&p).Error
	return p
}

func defaultAdminName(u *database.User) string {
	if u.Role == "admin" {
		return "超级管理员"
	}
	return u.Username
}

// validPassword 校验密码长度（按字符算，避免中文密码被按字节误判）。
func validPassword(pw string, min int) bool {
	if min < 6 {
		min = 6
	}
	return utf8.RuneCountInString(pw) >= min
}
