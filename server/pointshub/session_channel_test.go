package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// newChannelTestDB 造一份能跑登录链路的库：有 jwt_secret、有超管、有成员。
func newChannelTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.InitDB(filepath.Join(t.TempDir(), "channel.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := businessconfig.Migrate(db); err != nil {
		t.Fatalf("business config migrate: %v", err)
	}
	if err := sysSet(db, "jwt_secret", "channel-test-secret-0123456789"); err != nil {
		t.Fatalf("seed jwt secret: %v", err)
	}
	pw, err := auth.HashPassword("Passw0rd123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	admin := database.User{Username: "boss", Password: pw, Role: "admin", Status: 1, AuthVersion: 1, SuperAdminSlot: func() *int { v := 1; return &v }()}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	mpw, _ := auth.HashPassword("12345678")
	m := Member{Code: "A001", Name: "张三", GroupName: "一车间", Status: "active", Credential: "123456", PasswordHash: mpw, PersonalToken: "PTTESTTOKEN000000000000000000AA"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}
	// 关掉验证码：本文件验的是会话通道，不是验证码。
	if err := sysSet(db, sysKeyLoginCaptcha, "false"); err != nil {
		t.Fatalf("disable captcha: %v", err)
	}
	return db
}

// postJSON 发一次登录；gateway=true 时把请求标成从网关 socket 进来的，并临时把
// config.C.GatewayPrefix 指到网关前缀（Cookie 的 Path 取自它）。
func postJSON(t *testing.T, db *gorm.DB, path string, body string, gateway bool) *httptest.ResponseRecorder {
	t.Helper()
	oldPrefix := config.C.GatewayPrefix
	oldFnOS := config.C.FnOSApp
	if gateway {
		config.C.GatewayPrefix = "/app/techfunway-points-hub"
		config.C.FnOSApp = true
	} else {
		config.C.GatewayPrefix = ""
		config.C.FnOSApp = false
	}
	defer func() { config.C.GatewayPrefix = oldPrefix; config.C.FnOSApp = oldFnOS }()

	router := gin.New()
	router.POST(path, func(c *gin.Context) {
		if strings.HasSuffix(path, "member/login") {
			handleMemberLogin(db)(c)
			return
		}
		handleUnifiedLogin(db)(c)
	})
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if gateway {
		req = req.WithContext(user.MarkFnOSGateway(req.Context()))
		req.Header.Set("X-Trim-Userid", "7")
		req.Header.Set("X-Trim-Username", "mini")
		req.Header.Set("X-Trim-Isadmin", "true")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func cookieOf(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, ck := range w.Result().Cookies() {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func tokenFrom(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析登录响应: %v / %s", err, w.Body.String())
	}
	if payload.Data.Token == "" {
		t.Fatalf("登录没返回令牌: %s", w.Body.String())
	}
	return payload.Data.Token
}

// TestAdminLoginIssuesGatewaySessionCookie 网关域登录要种 Cookie，且 Path 必须是网关前缀。
func TestAdminLoginIssuesGatewaySessionCookie(t *testing.T) {
	db := newChannelTestDB(t)
	w := postJSON(t, db, "/api/pointshub/auth/login", `{"account":"boss","password":"Passw0rd123"}`, true)
	if w.Code != http.StatusOK {
		t.Fatalf("管理员登录应成功，实际 %d %s", w.Code, w.Body.String())
	}
	ck := cookieOf(t, w, adminCookieName)
	if ck == nil {
		t.Fatal("网关域登录没种管理员会话 Cookie")
	}
	if !ck.HttpOnly {
		t.Error("会话 Cookie 必须是 HttpOnly")
	}
	if ck.Path != "/app/techfunway-points-hub" {
		t.Errorf("Cookie Path = %q，应为网关前缀", ck.Path)
	}
	if ck.MaxAge <= 0 {
		t.Errorf("Cookie Max-Age = %d，应为正", ck.MaxAge)
	}
}

// TestDirectLoginDoesNotIssueCookie 直连端口保持纯 JWT，不多落一份凭证。
func TestDirectLoginDoesNotIssueCookie(t *testing.T) {
	db := newChannelTestDB(t)
	w := postJSON(t, db, "/api/pointshub/auth/login", `{"account":"boss","password":"Passw0rd123"}`, false)
	if w.Code != http.StatusOK {
		t.Fatalf("直连登录应成功，实际 %d %s", w.Code, w.Body.String())
	}
	if cookieOf(t, w, adminCookieName) != nil {
		t.Error("直连登录不该种会话 Cookie")
	}
}

// TestMemberLoginIssuesOwnCookie 成员会话用自己的 Cookie 名，不与管理员会话混用。
func TestMemberLoginIssuesOwnCookie(t *testing.T) {
	db := newChannelTestDB(t)
	w := postJSON(t, db, "/api/pointshub/member/login", `{"code":"A001","password":"12345678"}`, true)
	if w.Code != http.StatusOK {
		t.Fatalf("成员登录应成功，实际 %d %s", w.Code, w.Body.String())
	}
	if cookieOf(t, w, memberCookieName) == nil {
		t.Fatal("网关域成员登录没种 ph_member Cookie")
	}
	if cookieOf(t, w, adminCookieName) != nil {
		t.Error("成员登录不该种管理员会话 Cookie")
	}
}

// TestAdminGuardAcceptsAllThreeChannels requireAdmin 认 Authorization / X-App-Token / Cookie 三条通道；
// 都没有则 401。这是网关模式能不能用的关键——网关接入层吃掉了 Authorization。
func TestAdminGuardAcceptsAllThreeChannels(t *testing.T) {
	db := newChannelTestDB(t)
	tok := tokenFrom(t, postJSON(t, db, "/api/pointshub/auth/login", `{"account":"boss","password":"Passw0rd123"}`, true))

	call := func(mutate func(*http.Request)) int {
		router := gin.New()
		router.GET("/api/pointshub/admin/overview", requireAdmin(db, ""), func(c *gin.Context) { c.String(http.StatusOK, "ok") })
		req := httptest.NewRequest(http.MethodGet, "/api/pointshub/admin/overview", nil)
		mutate(req)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	cases := []struct {
		name   string
		want   int
		mutate func(*http.Request)
	}{
		{"Authorization", http.StatusOK, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }},
		{"X-App-Token", http.StatusOK, func(r *http.Request) { r.Header.Set("X-App-Token", tok) }},
		{"Cookie", http.StatusOK, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: adminCookieName, Value: tok}) }},
		{"无凭证", http.StatusUnauthorized, func(r *http.Request) {}},
		{"坏令牌", http.StatusUnauthorized, func(r *http.Request) { r.Header.Set("X-App-Token", tok[:len(tok)-3]+"zzz") }},
	}
	for _, tc := range cases {
		if got := call(tc.mutate); got != tc.want {
			t.Errorf("%s: status=%d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestMemberGuardRejectsAdminToken 成员守卫不能认管理员令牌（两条会话互不通用）。
func TestMemberGuardRejectsAdminToken(t *testing.T) {
	db := newChannelTestDB(t)
	adminTok := tokenFrom(t, postJSON(t, db, "/api/pointshub/auth/login", `{"account":"boss","password":"Passw0rd123"}`, false))
	router := gin.New()
	router.GET("/me", requireMember(db), func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("管理员令牌被成员守卫接受，作用域串了")
	}
}

// TestLogoutClearsBothCookies 退出必须把管理员与成员两份 Cookie 一起清掉：
// Cookie 不分端口，共用设备上下一个人不能继承上一个人的会话。
func TestLogoutClearsBothCookies(t *testing.T) {
	// 建一份真实库：退出虽然不查库，但路由要与真实环境同参注册。
	newChannelTestDB(t)
	oldPrefix := config.C.GatewayPrefix
	config.C.GatewayPrefix = "/app/techfunway-points-hub"
	defer func() { config.C.GatewayPrefix = oldPrefix }()
	router := gin.New()
	router.POST("/api/pointshub/auth/logout", handleAuthLogout())
	req := httptest.NewRequest(http.MethodPost, "/api/pointshub/auth/logout", nil)
	req = req.WithContext(user.MarkFnOSGateway(req.Context()))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("退出应幂等成功，实际 %d", w.Code)
	}
	for _, name := range []string{adminCookieName, memberCookieName} {
		ck := cookieOf(t, w, name)
		if ck == nil {
			t.Fatalf("退出没清 %s Cookie", name)
		}
		if ck.MaxAge >= 0 || ck.Value != "" {
			t.Errorf("%s Cookie 没被清掉：value=%q maxAge=%d", name, ck.Value, ck.MaxAge)
		}
	}
}
