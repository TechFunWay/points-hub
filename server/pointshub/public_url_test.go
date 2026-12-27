package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/gin-gonic/gin"
)

func publicURLTx(t *testing.T, path, host string, headers map[string]string) string {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
	c.Request.Host = host
	for k, v := range headers {
		c.Request.Header.Set(k, v)
	}
	return publicBaseURL(c)
}

// TestPublicBaseURLGatewayUsesNativePort 锁定：网关请求生成的二维码地址是「主机:应用端口」的原生直连地址，
// 不能带 /app/<包名> 网关前缀，也不能用网关端口（5643 / 13080）。
func TestPublicBaseURLGatewayUsesNativePort(t *testing.T) {
	oldPrefix, oldPort := config.C.GatewayPrefix, config.C.Port
	defer func() { config.C.GatewayPrefix, config.C.Port = oldPrefix, oldPort }()
	config.C.GatewayPrefix = "/app/techfunway-points-hub"
	config.C.Port = 8915

	path := "/app/techfunway-points-hub/api/pointshub/admin/entry-code"
	if got := publicURLTx(t, path, "172.18.99.151", nil); got != "http://172.18.99.151:8915" {
		t.Fatalf("网关 Host 无端口时 = %q", got)
	}
	if got := publicURLTx(t, path, "172.18.99.151:5643", nil); got != "http://172.18.99.151:8915" {
		t.Fatalf("网关 Host 带网关端口时 = %q", got)
	}
	if got := publicURLTx(t, path, "172.18.99.30:13080", map[string]string{"X-Forwarded-Proto": "https"}); got != "http://172.18.99.30:8915" {
		t.Fatalf("网关 https 时仍应给原生 http 端口 = %q", got)
	}
	if got := publicURLTx(t, path, "127.0.0.1:5643", map[string]string{"X-Forwarded-Host": "172.18.99.151"}); got != "http://172.18.99.151:8915" {
		t.Fatalf("X-Forwarded-Host 时 = %q", got)
	}
	if strings.Contains(publicURLTx(t, path, "172.18.99.151", nil), "/app/") {
		t.Fatal("网关地址不能带 GatewayPrefix")
	}

	// 直连端口访问保持当前来源地址（含端口）。
	if got := publicURLTx(t, "/api/pointshub/admin/entry-code", "192.168.1.20:8915", nil); got != "http://192.168.1.20:8915" {
		t.Fatalf("直连 = %q", got)
	}
	if got := publicURLTx(t, "/api/pointshub/admin/entry-code", "example.com:8915", map[string]string{"X-Forwarded-Proto": "https"}); got != "https://example.com:8915" {
		t.Fatalf("直连 https = %q", got)
	}
}

// TestPublicTemplateExposesPublicBaseURL 公开模板带 public_base_url，前端才不用 window.location 拼网关地址。
func TestPublicTemplateExposesPublicBaseURL(t *testing.T) {
	db := newConfigTestDB(t)
	r := gin.New()
	r.GET("/tpl", handlePublicTemplate(db))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.9:8915/tpl", nil)
	req.Host = "192.168.1.9:8915"
	r.ServeHTTP(w, req)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	d, _ := out["data"].(map[string]interface{})
	if d == nil || d["public_base_url"] != "http://192.168.1.9:8915" {
		t.Fatalf("public_base_url 缺失: %v", out["data"])
	}
}

// 统一校验：从飞牛网关入口进入时，所有对外生成的分享/二维码链接都指向应用直连地址，
// 从直连端口进入时则保留当前访问来源，不能写死网关前缀或网关端口。
func TestGatewayShareLinksFromHandlers(t *testing.T) {
	oldPrefix, oldPort := config.C.GatewayPrefix, config.C.Port
	defer func() { config.C.GatewayPrefix, config.C.Port = oldPrefix, oldPort }()
	config.C.GatewayPrefix = "/app/techfunway-points-hub"
	config.C.Port = 8915

	db := newConfigTestDB(t)
	if err := db.Model(&businessconfig.Entity{}).Where("key = ?", "credential_mode").Update("value", "query_code").Error; err != nil {
		t.Fatalf("set credential_mode: %v", err)
	}
	const gwPrefix = "/app/techfunway-points-hub/api"
	r := gin.New()
	r.GET(gwPrefix+"/pointshub/admin/entry-code", handleEntryCode(db))
	r.GET(gwPrefix+"/pointshub/admin/bigscreen-link", handleBigScreenLink(db))
	r.POST(gwPrefix+"/pointshub/admin/members", handleCreateMember(db))
	r.POST(gwPrefix+"/pointshub/admin/members/:id/reset-credential", handleResetCredential(db))
	r.GET(gwPrefix+"/pointshub/admin/members/:id/qrcode", handleMemberQRCode(db))

	do := func(method, path, body string) map[string]interface{} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "http://172.18.99.151:5643"+path, strings.NewReader(body))
		req.Host = "172.18.99.151:5643"
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s http=%d body=%s", method, path, w.Code, w.Body.String())
		}
		var out map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s invalid json: %v", method, path, err)
		}
		d, _ := out["data"].(map[string]interface{})
		if d == nil {
			t.Fatalf("%s %s data missing: %s", method, path, w.Body.String())
		}
		return d
	}

	if got := do(http.MethodGet, gwPrefix+"/pointshub/admin/entry-code", ""); got["url"] != "http://172.18.99.151:8915/#/q" {
		t.Fatalf("入口码链接 = %v", got["url"])
	}
	created := do(http.MethodPost, gwPrefix+"/pointshub/admin/members", `{"code":"LINK01","name":"链接验收"}`)
	createdURL, _ := created["url"].(string)
	if !strings.HasPrefix(createdURL, "http://172.18.99.151:8915/#/s/") || strings.Contains(createdURL, "/app/") {
		t.Fatalf("新增成员链接 = %q", createdURL)
	}
	memberID := int(created["id"].(float64))
	reset := do(http.MethodPost, gwPrefix+"/pointshub/admin/members/"+itoa(memberID)+"/reset-credential", "{}")
	resetURL, _ := reset["url"].(string)
	if !strings.HasPrefix(resetURL, "http://172.18.99.151:8915/#/s/") || resetURL == createdURL {
		t.Fatalf("重置凭证链接 = %q（旧=%q）", resetURL, createdURL)
	}
	qr := do(http.MethodGet, gwPrefix+"/pointshub/admin/members/"+itoa(memberID)+"/qrcode", "")
	if qr["url"] != resetURL {
		t.Fatalf("成员二维码链接 = %v，期望 %q", qr["url"], resetURL)
	}
	bs := do(http.MethodGet, gwPrefix+"/pointshub/admin/bigscreen-link", "")
	bsURL, _ := bs["url"].(string)
	if !strings.HasPrefix(bsURL, "http://172.18.99.151:8915/#/bigscreen?token=") || strings.Contains(bsURL, "/app/") {
		t.Fatalf("大屏链接 = %q", bsURL)
	}

	// 直连端口请求同样返回当前来源，不受网关配置影响。
	direct := httptest.NewRecorder()
	dreq := httptest.NewRequest(http.MethodGet, "http://192.168.1.20:8915/pointshub/admin/entry-code", nil)
	dreq.Host = "192.168.1.20:8915"
	r.GET("/pointshub/admin/entry-code", handleEntryCode(db))
	r.ServeHTTP(direct, dreq)
	var dout map[string]interface{}
	_ = json.Unmarshal(direct.Body.Bytes(), &dout)
	dd, _ := dout["data"].(map[string]interface{})
	if dd == nil || dd["url"] != "http://192.168.1.20:8915/#/q" {
		t.Fatalf("直连入口码链接 = %v", dout["data"])
	}
}

func TestRedemptionMemberViewQrURL(t *testing.T) {
	oldPrefix, oldPort := config.C.GatewayPrefix, config.C.Port
	defer func() { config.C.GatewayPrefix, config.C.Port = oldPrefix, oldPort }()
	config.C.GatewayPrefix = "/app/techfunway-points-hub"
	config.C.Port = 8915

	token := "tok123"
	pending := &Redemption{Status: "pending", QrToken: &token}
	done := &Redemption{Status: "approved", QrToken: &token}

	gatewayCtx := func() *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "http://172.18.99.151:5643/app/techfunway-points-hub/api/pointshub/me/redemptions", nil)
		c.Request.Host = "172.18.99.151:5643"
		return c
	}
	if got := redemptionMemberView(gatewayCtx(), pending)["qr_url"]; got != "http://172.18.99.151:8915/#/r/tok123" {
		t.Fatalf("网关兑换链接 = %v", got)
	}
	if _, ok := redemptionMemberView(gatewayCtx(), done)["qr_url"]; ok {
		t.Fatal("已处理兑换单不应返回兑换链接")
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "http://192.168.1.20:8915/api/pointshub/me/redemptions", nil)
	c.Request.Host = "192.168.1.20:8915"
	if got := redemptionMemberView(c, pending)["qr_url"]; got != "http://192.168.1.20:8915/#/r/tok123" {
		t.Fatalf("直连兑换链接 = %v", got)
	}
}
