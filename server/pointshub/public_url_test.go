package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
