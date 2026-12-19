package pointshub

import (
	"strconv"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// balanceOf 余额=流水实时聚合（设计决策：不存冗余字段，避免与流水不一致）。
func balanceOf(db *gorm.DB, memberID uint) int {
	var sum *int
	if err := db.Model(&Ledger{}).Where("member_id = ?", memberID).Select("COALESCE(SUM(delta),0)").Scan(&sum).Error; err != nil || sum == nil {
		return 0
	}
	return *sum
}

func memberView(m *Member, balance int) gin.H {
	var email, phone interface{}
	if m.Email != nil {
		email = *m.Email
	}
	if m.Phone != nil {
		phone = *m.Phone
	}
	return gin.H{
		"id": m.ID, "code": m.Code, "account": m.Account, "name": m.Name, "group_name": m.GroupName,
		"status": m.Status, "balance": balance, "created_at": m.CreatedAt,
		"has_password": m.PasswordHash != "",
		"email":        email, "phone": phone, "has_fn_os": m.FnOSUserID != nil,
	}
}

// handleMe 成员首页：姓名、编号、分组、余额（FR-015 只看自己，身份取自令牌）。
func handleMe(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		if m == nil {
			response.ErrorUnauthorized(c, "请先查询身份")
			return
		}
		response.Success(c, memberView(m, balanceOf(db, m.ID)))
	}
}

// handleMyLedger 成员流水：强制注入令牌中的 member_id，忽略任何前端传参（FR-018 数据隔离）。
func handleMyLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := memberOf(c)
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
		if page < 1 {
			page = 1
		}
		if size < 1 || size > 100 {
			size = 20
		}
		q := db.Model(&Ledger{}).Where("member_id = ?", m.ID)
		switch c.Query("type") {
		case "reward":
			q = q.Where("delta > 0")
		case "penalty":
			q = q.Where("delta < 0 AND category <> 'redeem'")
		case "redeem":
			q = q.Where("category = ?", "redeem")
		}
		var total int64
		q.Count(&total)
		var rows []Ledger
		q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		response.SuccessPage(c, rows, total, page, size)
	}
}

// handlePublicTemplate 公开只读：登录页所需的最小信息（登录方式、扫码方式与术语），不泄露任何积分数据。
func handlePublicTemplate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		terms := businessconfig.JSON(db, "terms")
		mode := businessconfig.String(db, "credential_mode")
		if mode == "" {
			mode = "query_code"
		}
		loginMode := businessconfig.String(db, "member_login_mode")
		if loginMode == "" {
			loginMode = "account_password"
		}
		response.Success(c, gin.H{
			"site_name": sysGet(db, sysKeySiteName, "积分管家"),
			// 外观系统默认值：登录页与未登录页面也按这套值渲染，登录后再叠加个人偏好。
			"display_mode":            systemDisplayMode(db),
			"font_scale":              systemFontScale(db),
			"brand_color":             systemBrandColor(db),
			"member_login_mode":       loginMode,
			"credential_mode":         mode,
			"credential_length":       businessconfig.Int(db, "credential_length"),
			"require_code_with_query": businessconfig.Bool(db, "require_code_with_query"),
			"terms":                   terms,
			"remember_enabled":        businessconfig.Bool(db, "allow_remember_credential"),
			"login_captcha_required":  loginCaptchaRequired(db),
			// 二维码 / 复制链接的统一基址：网关请求下是应用原生 IP:端口（不带网关前缀），直连就是当前地址。
			"public_base_url": publicBaseURL(c),
		})
	}
}
