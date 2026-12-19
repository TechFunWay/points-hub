package pointshub

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type loginReq struct {
	QueryCode   string      `json:"query_code"`
	Code        string      `json:"code"`
	Password    string      `json:"password"`
	Token       string      `json:"token"`
	CaptchaID   interface{} `json:"captcha_id"`
	CaptchaCode string      `json:"captcha_code"`
}

// parseCaptchaID 兼容前端把 id 当数字或字符串传（mock 是 cap_xxx 字符串）。
func parseCaptchaID(v interface{}) uint {
	switch x := v.(type) {
	case float64:
		return uint(x)
	case string:
		n, _ := strconv.ParseUint(strings.TrimSpace(x), 10, 64)
		return uint(n)
	}
	return 0
}

// handleMemberLogin 成员登录：扫码令牌与「成员使用方式」两条路。
//   - token：个人码扫即识别，仅在「个人唯一码」入口方式下生效，属于持有凭证，不再要求图形验证码；
//   - query_code：统一码+查询码（可要求同时输编号），只在此模式可用；
//   - account_password / employee_password：编号+密码，表单提交通用。
func handleMemberLogin(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req loginReq
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		loginMode := businessconfig.String(db, "member_login_mode")
		if loginMode == "" {
			loginMode = "account_password"
		}
		var m Member
		var credValue string
		// 扫码带出的个人码令牌：只有「个人唯一码」入口方式把码本身当凭证。
		// 查询码/账号密码模式下必须走查询码或密码验证，否则拿到工牌照片就能直接进成员端。
		if tok := strings.ToUpper(strings.TrimSpace(req.Token)); tok != "" {
			if businessconfig.String(db, "credential_mode") != "personal_qrcode" {
				response.ErrorForbidden(c, "当前未启用个人码直接进入，请使用查询码或账号登录")
				return
			}
			if msg := verifyCaptcha(db, parseCaptchaID(req.CaptchaID), req.CaptchaCode, false); msg != "" {
				response.Error(c, 422, CodeCaptchaInvalid, msg)
				return
			}
			if err := db.Where("personal_token = ? AND status = ?", tok, "active").First(&m).Error; err != nil {
				rejectLogin(c, db, tok, "二维码无效或成员已停用")
				return
			}
			clearFails(db, attemptKey(c, tok))
			issueLoginToken(c, db, &m)
			return
		}
		switch loginMode {
		case "query_code":
			qc := strings.ToUpper(strings.TrimSpace(req.QueryCode))
			if qc == "" {
				response.ErrorBadRequest(c, "请输入查询码")
				return
			}
			if req.Code != "" || req.Password != "" {
				response.ErrorForbidden(c, "当前使用查询码登录，请从查询页输入查询码")
				return
			}
			if msg := verifyCaptcha(db, parseCaptchaID(req.CaptchaID), req.CaptchaCode, true); msg != "" {
				response.Error(c, 422, CodeCaptchaInvalid, msg)
				return
			}
			if len(qc) > 12 {
				response.ErrorBadRequest(c, "查询码不正确")
				return
			}
			needCode := businessconfig.Bool(db, "require_code_with_query")
			if needCode && strings.TrimSpace(req.Code) == "" {
				response.ErrorBadRequest(c, "请输入编号与查询码")
				return
			}
			credValue = qc
			q := db.Where("credential = ? AND status = ?", qc, "active")
			if needCode {
				q = q.Where("code = ?", strings.TrimSpace(req.Code))
			}
			if err := q.First(&m).Error; err != nil {
				rejectLogin(c, db, credValue, "查询码无效")
				return
			}
		default:
			if strings.TrimSpace(req.QueryCode) != "" {
				response.ErrorForbidden(c, "当前未启用查询码登录，请使用管理员配置的登录方式")
				return
			}
			credValue = strings.TrimSpace(req.Code)
			loginLabel := "账号"
			if loginMode == "employee_password" {
				loginLabel = "工号"
			}
			if credValue == "" || req.Password == "" {
				response.ErrorBadRequest(c, "请输入"+loginLabel+"和密码")
				return
			}
			if msg := verifyCaptcha(db, parseCaptchaID(req.CaptchaID), req.CaptchaCode, true); msg != "" {
				response.Error(c, 422, CodeCaptchaInvalid, msg)
				return
			}
			mm, ok := findPasswordLoginMember(db, loginMode, credValue)
			if !ok {
				rejectLogin(c, db, credValue, loginLabel+"或密码错误")
				return
			}
			m = *mm
			// 后台只设过查询码、没设密码时给更准确的提示，避免成员反复试错。
			if m.PasswordHash == "" {
				response.Error(c, 401, CodeMemberBadCred, "该成员还未设置密码，请联系管理员")
				return
			}
			if !auth.VerifyPassword(m.PasswordHash, req.Password) {
				rejectLogin(c, db, credValue, loginLabel+"或密码错误")
				return
			}
		}
		clearFails(db, attemptKey(c, credValue))
		issueLoginToken(c, db, &m)
	}
}

// findPasswordLoginMember 按成员使用方式查找账号密码 / 工号密码登录的成员：
//   - account_password：先按成员「账号」不区分大小写匹配，再回退旧数据用的「编号」；
//   - employee_password：只按「工号」（code）匹配。
func findPasswordLoginMember(db *gorm.DB, loginMode, cred string) (*Member, bool) {
	cred = strings.TrimSpace(cred)
	if cred == "" {
		return nil, false
	}
	var m Member
	if loginMode == "account_password" {
		if err := db.Where("status = ? AND LOWER(account) = LOWER(?)", "active", cred).First(&m).Error; err == nil {
			return &m, true
		}
		// 账号框同时接受邮箱与手机号：邮箱一定含 @，手机号只由数字组成，
		// 与账号、编号不会混淆；顺序在账号之后，保持老用户输入习惯。
		if strings.Contains(cred, "@") {
			if err := db.Where("status = ? AND email = ?", "active", database.NormalizeEmail(cred)).First(&m).Error; err == nil {
				return &m, true
			}
		}
		if phone := database.NormalizePhone(cred); phone != "" {
			if err := db.Where("status = ? AND phone = ?", "active", phone).First(&m).Error; err == nil {
				return &m, true
			}
		}
	}
	if err := db.Where("code = ? AND status = ?", cred, "active").First(&m).Error; err == nil {
		return &m, true
	}
	return nil, false
}

func issueLoginToken(c *gin.Context, db *gorm.DB, m *Member) {
	ttl := businessconfig.Int(db, "member_session_hours")
	if ttl < 1 {
		ttl = 8
	}
	tok, err := issueMemberToken(db, m, ttl)
	if err != nil {
		response.ErrorInternal(c, "登录失败，请稍后重试")
		return
	}
	// 网关域上带不进 Authorization，成员会话同样要落一份 Cookie（Path=网关前缀）；
	// 直连请求由 issueSessionCookie 自己判出来，不会多落凭证。
	issueSessionCookie(c, memberCookieName, tok, time.Duration(ttl)*time.Hour)
	response.Success(c, gin.H{"token": tok, "member": memberView(m, balanceOf(db, m.ID))})
}

func rejectLogin(c *gin.Context, db *gorm.DB, cred, msg string) {
	locked, minutes := noteFail(db, attemptKey(c, cred))
	if locked {
		response.Error(c, 429, CodeMemberLocked, fmt.Sprintf("失败次数过多，已锁定 %d 分钟", minutes))
		return
	}
	response.Error(c, 401, CodeMemberBadCred, msg)
}
