package pointshub

import (
	"net/http"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
)

// 网关域会话通道（2026-12-14，参照用药管理 / 记事本的双入口实现）。
//
// 飞牛统一网关会把请求里的 Authorization 当成**它自己的**会话凭证：应用自签的 JWT
// 到那儿必然认不出来，接入层直接回 200 纯文本 "invalid token"，请求根本进不了应用
// （真机实测同一枚令牌：直连端口 200、网关前缀下 invalid token）。所以网关域上必须
// 换一条通道传登录态——HttpOnly Cookie（Path=网关前缀）+ X-App-Token 头兜底；
// 后者是给飞牛 App 手机 WebView 留的（它可能不保存也不发送 Cookie，记事本 1.5.2 踩过）。
//
// 直连端口维持原样只认 Authorization：Cookie 的 Path 带网关前缀，直连路径上浏览器
// 根本不会把它发过来，两侧鉴权边界因此天然不重叠（AGENTS 双入口硬要求）。
const (
	// adminCookieName 沿用底座 user 包的会话 Cookie 名：飞牛一键登录（POST /auth/fnos/login）
	// 由底座按这个名字种 Cookie，本应用的管理员账密登录也种同一个名字，一条通道认两种来路。
	adminCookieName = "token"
	// memberCookieName 成员令牌不是底座 user，单独一个名字，绝不与管理员会话互相顶替。
	memberCookieName = "ph_member"
	// appTokenHeader 网关域上的自定义令牌头（不带 Authorization 字样，不被接入层吃掉）。
	appTokenHeader = "X-App-Token"
)

// sessionToken 按 Authorization → X-App-Token → Cookie 的顺序取令牌。
// 三条通道解出的都是本应用（或底座）签发的 JWT，谁能进哪个门仍由调用方判定：
// requireAdmin 只认底座 user 令牌，requireMember 只认 scope=member 令牌，互不通用。
func sessionToken(c *gin.Context, cookieName string) string {
	if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if t := strings.TrimSpace(c.GetHeader(appTokenHeader)); t != "" {
		return t
	}
	if cookieName == "" {
		return ""
	}
	if v, err := c.Cookie(cookieName); err == nil {
		return v
	}
	return ""
}

// cookieSecure 只在网关请求上判定：飞牛网关在局域网走 http，
// 只有本地 TLS 或反代明确标了 https 才加 Secure，否则 Cookie 在 http 下存不住。
// 口径与底座 user.sessionCookieSecure 一致。
func cookieSecure(c *gin.Context) bool {
	if !user.IsFnOSGatewayRequest(c.Request) {
		return false
	}
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

// cookiePath 会话 Cookie 的 Path：网关前缀（去掉尾斜杠）。
// 前缀为空说明不是飞牛形态，此时不种 Cookie（返回空串）。
func cookiePath() string {
	prefix := strings.TrimSuffix(strings.TrimSpace(config.C.GatewayPrefix), "/")
	if prefix == "" || prefix == "/" {
		return ""
	}
	return prefix
}

// issueSessionCookie 在请求确实来自飞牛网关时种会话 Cookie；直连端口保持纯 JWT，
// 不种 Cookie——避免同一份令牌在两个入口上留下两份可读凭证。
func issueSessionCookie(c *gin.Context, name, token string, ttl time.Duration) {
	path := cookiePath()
	if name == "" || token == "" || path == "" || !user.IsFnOSGatewayRequest(c.Request) {
		return
	}
	secs := int(ttl.Seconds())
	if secs < 60 {
		secs = 60
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, token, secs, path, "", cookieSecure(c), true)
}

// clearSessionCookies 退出登录时清掉两个会话 Cookie。
// Cookie 不分端口，所以退出必须把管理员与成员两条都清，防止共用设备上下一个人还留着会话。
func clearSessionCookies(c *gin.Context) {
	path := cookiePath()
	if path == "" {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(adminCookieName, "", -1, path, "", cookieSecure(c), true)
	c.SetCookie(memberCookieName, "", -1, path, "", cookieSecure(c), true)
}

// handleAuthLogout 幂等退出：清网关域 Cookie，前端再清自己的 localStorage。
// 挂公开面——会话已过期时也必须成功，不能回 401 把用户卡在「退不出去」。
func handleAuthLogout() gin.HandlerFunc {
	return func(c *gin.Context) {
		clearSessionCookies(c)
		response.Success(c, gin.H{"ok": true})
	}
}
