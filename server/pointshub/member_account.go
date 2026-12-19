package pointshub

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/sysconfig"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// normalizeMemberContact 把成员邮箱/手机号规范成指针：空串落 NULL，格式只做最低
// 限度校验——它们是登录名，不是联系方式，真正的归属验证留给以后的验证码通道。
func normalizeMemberContact(email, phone string) (*string, *string, string) {
	var emailPtr, phonePtr *string
	if e := database.NormalizeEmail(email); e != "" {
		if !strings.Contains(e, "@") || strings.HasPrefix(e, "@") || strings.HasSuffix(e, "@") {
			return nil, nil, "邮箱格式不正确"
		}
		if len(e) > 128 {
			return nil, nil, "邮箱长度不能超过 128 个字符"
		}
		emailPtr = &e
	}
	if p := database.NormalizePhone(phone); p != "" {
		if len(p) < 6 || len(p) > 20 {
			return nil, nil, "手机号格式不正确"
		}
		phonePtr = &p
	}
	return emailPtr, phonePtr, ""
}

// ensureMemberContactFree 校验邮箱/手机号没有被其他成员占用。
func ensureMemberContactFree(db *gorm.DB, excludeID uint, email, phone *string) string {
	if email != nil {
		var n int64
		q := db.Model(&Member{}).Where("email = ?", *email)
		if excludeID > 0 {
			q = q.Where("id <> ?", excludeID)
		}
		if err := q.Count(&n).Error; err != nil {
			return "检查邮箱是否重复失败"
		}
		if n > 0 {
			return "该邮箱已被其他成员使用"
		}
	}
	if phone != nil {
		var n int64
		q := db.Model(&Member{}).Where("phone = ?", *phone)
		if excludeID > 0 {
			q = q.Where("id <> ?", excludeID)
		}
		if err := q.Count(&n).Error; err != nil {
			return "检查手机号是否重复失败"
		}
		if n > 0 {
			return "该手机号已被其他成员使用"
		}
	}
	return ""
}

// fnosMemberCode 给自动开通的飞牛成员生成编号：F+飞牛 UID，冲突时加序号。
func fnosMemberCode(db *gorm.DB, fnosUserID uint) string {
	base := "F" + strconv.Itoa(int(fnosUserID))
	candidate := base
	for i := 2; ; i++ {
		var n int64
		if err := db.Model(&Member{}).Where("code = ?", candidate).Count(&n).Error; err != nil || n == 0 {
			return candidate
		}
		candidate = base + "-" + strconv.Itoa(i)
	}
}

// memberAccountFree 判断账号是否未被占用（账号不区分大小写）。
func memberAccountFree(db *gorm.DB, account string, excludeID uint) bool {
	if account == "" {
		return true
	}
	var n int64
	q := db.Model(&Member{}).Where("LOWER(account) = LOWER(?)", account)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	return q.Count(&n).Error == nil && n == 0
}

// handleMemberFnOSLogin 成员端飞牛授权登录（只在网关入口可用）。
//
// 三种情况：
//   - 已绑定：直接进成员端；
//   - 未绑定且带了成员账号密码（mode=bind）：验证后把飞牛身份绑到该成员；
//   - 未绑定且没有账号（默认，跳过建号）：落一条只含飞牛 id 的成员记录直接进，
//     用户不用填任何东西，后期可在「账号设置」里补账号密码。
//
// fnosMemberRegistrationAllowed 与统一登录的 can_register 同口径：
// 允许注册开关为 true，或者还没有任何管理员账号（首次安装）时允许。
func fnosMemberRegistrationAllowed(db *gorm.DB) bool {
	if v, err := sysconfig.GetConfig(db, "allow_register", 0); err == nil && v == "true" {
		return true
	}
	var n int64
	db.Model(&database.User{}).Count(&n)
	return n == 0
}

func handleMemberFnOSLogin(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 直连端口不提供飞牛登录（双入口隔离）：按「接口不存在」处理，不暴露这条路由。
		if !user.IsFnOSGatewayRequest(c.Request) {
			response.ErrorNotFound(c, "接口不存在")
			return
		}
		identity, ok := user.GatewayFnOSIdentity(c)
		if !ok {
			response.ErrorUnauthorized(c, "请从飞牛桌面入口使用飞牛登录")
			return
		}
		var req struct {
			Mode     string `json:"mode"`
			Account  string `json:"account"`
			Password string `json:"password"`
		}
		_ = c.ShouldBindJSON(&req)

		var m Member
		err := db.Where("fn_os_user_id = ?", identity.UserID).First(&m).Error
		provisioned := false
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				response.ErrorInternal(c, "登录失败，请稍后重试")
				return
			}
			if req.Mode == "bind" {
				account := strings.TrimSpace(req.Account)
				if account == "" || req.Password == "" {
					response.ErrorBadRequest(c, "请输入成员账号与密码")
					return
				}
				found, ok := findPasswordLoginMember(db, "account_password", account)
				if !ok || found.PasswordHash == "" || !auth.VerifyPassword(found.PasswordHash, req.Password) {
					response.Error(c, 401, CodeMemberBadCred, "账号或密码错误")
					return
				}
				if found.FnOSUserID != nil && *found.FnOSUserID != identity.UserID {
					response.Error(c, 409, CodeMemberBadCred, "该成员已绑定其他飞牛账号")
					return
				}
				if err := db.Model(found).Update("fn_os_user_id", identity.UserID).Error; err != nil {
					response.ErrorInternal(c, "绑定失败，请稍后重试")
					return
				}
				found.FnOSUserID = &identity.UserID
				m = *found
			} else if req.Mode == "register" {
				if !fnosMemberRegistrationAllowed(db) {
					response.Error(c, 403, response.CodeRegisterDisabled, "当前未开放注册功能")
					return
				}
				account := strings.TrimSpace(req.Account)
				if account == "" {
					response.ErrorBadRequest(c, "请输入账号")
					return
				}
				if msg := validateMemberPassword(db, req.Password); msg != "" {
					response.ErrorBadRequest(c, msg)
					return
				}
				if !memberAccountFree(db, account, 0) {
					response.ErrorBadRequest(c, "该账号已存在，请直接绑定已有账号")
					return
				}
				hashed, herr := auth.HashPassword(req.Password)
				if herr != nil {
					response.ErrorInternal(c, "密码保存失败")
					return
				}
				m = Member{
					Code:          fnosMemberCode(db, identity.UserID),
					Account:       account,
					Name:          identity.Username,
					Status:        "active",
					Credential:    newCredential(db),
					PersonalToken: newPersonalToken(db),
					PasswordHash:  hashed,
					FnOSUserID:    &identity.UserID,
				}
				if err := db.Create(&m).Error; err != nil {
					response.ErrorInternal(c, "创建成员账号失败，请稍后重试")
					return
				}
				provisioned = true
			} else {
				if !fnosMemberRegistrationAllowed(db) {
					response.Error(c, 403, response.CodeRegisterDisabled, "当前未开放注册功能")
					return
				}
				m = Member{
					Code:          fnosMemberCode(db, identity.UserID),
					Account:       "",
					Name:          identity.Username,
					Status:        "active",
					Credential:    newCredential(db),
					PersonalToken: newPersonalToken(db),
					FnOSUserID:    &identity.UserID,
				}
				if memberAccountFree(db, identity.Username, 0) {
					m.Account = identity.Username
				}
				if err := db.Create(&m).Error; err != nil {
					response.ErrorInternal(c, "开通成员身份失败，请稍后重试")
					return
				}
				provisioned = true
			}
		}
		if m.Status != "active" {
			response.ErrorForbidden(c, "该成员已被停用，请联系管理员")
			return
		}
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
		payload := gin.H{"token": tok, "member": memberView(&m, balanceOf(db, m.ID)), "provisioned": provisioned}
		// 关闭注册时不再拒绝飞牛登录，只说明「能进，但账号密码登录要自己设置」。
		if allow, cfgErr := sysconfig.GetConfig(db, "allow_register", 0); cfgErr == nil && allow != "true" {
			payload["notice"] = "本站未开放注册，已用飞牛身份进入；如需账号密码登录，请在「我的 → 账号设置」里设置。"
		}
		response.Success(c, payload)
	}
}

// handleMyAccount 成员自助设置账号：账号、密码、邮箱、手机号。
// 已设置过密码的成员改密码要带原密码，避免拿到别人手机就能改。
func handleMyAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		if m == nil {
			response.ErrorUnauthorized(c, "请先登录")
			return
		}
		var req struct {
			Account     *string `json:"account"`
			Password    string  `json:"password"`
			OldPassword string  `json:"old_password"`
			Email       *string `json:"email"`
			Phone       *string `json:"phone"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		upd := map[string]interface{}{}
		if req.Account != nil {
			account := strings.TrimSpace(*req.Account)
			if account != "" && !memberAccountFree(db, account, m.ID) {
				response.ErrorBadRequest(c, "账号已存在，不会覆盖")
				return
			}
			upd["account"] = account
		}
		if req.Password != "" {
			if m.PasswordHash != "" {
				if req.OldPassword == "" || !auth.VerifyPassword(m.PasswordHash, req.OldPassword) {
					response.ErrorBadRequest(c, "原密码不正确")
					return
				}
			}
			if msg := validateMemberPassword(db, req.Password); msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			h, err := auth.HashPassword(req.Password)
			if err != nil {
				response.ErrorInternal(c, "密码保存失败")
				return
			}
			upd["password_hash"] = h
		}
		if req.Email != nil || req.Phone != nil {
			email, phone := "", ""
			if req.Email != nil {
				email = *req.Email
			}
			if req.Phone != nil {
				phone = *req.Phone
			}
			emailPtr, phonePtr, msg := normalizeMemberContact(email, phone)
			if msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			if msg := ensureMemberContactFree(db, m.ID, emailPtr, phonePtr); msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			upd["email"] = nil
			upd["phone"] = nil
			if emailPtr != nil {
				upd["email"] = *emailPtr
			}
			if phonePtr != nil {
				upd["phone"] = *phonePtr
			}
		}
		if len(upd) == 0 {
			response.Success(c, memberView(m, balanceOf(db, m.ID)))
			return
		}
		if err := db.Model(m).Updates(upd).Error; err != nil {
			response.ErrorInternal(c, "保存失败，请重试")
			return
		}
		db.First(m, m.ID)
		response.Success(c, memberView(m, balanceOf(db, m.ID)))
	}
}
