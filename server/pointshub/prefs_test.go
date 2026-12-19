package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func prefsTestTokens(t *testing.T, db *gorm.DB) (string, string) {
	t.Helper()
	var u database.User
	if err := db.Where("username = ?", "boss").First(&u).Error; err != nil {
		t.Fatalf("load admin: %v", err)
	}
	adminTok, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), 12*time.Hour)
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}
	var m Member
	if err := db.Where("code = ?", "A001").First(&m).Error; err != nil {
		t.Fatalf("load member: %v", err)
	}
	memberTok, err := issueMemberToken(db, &m, 12)
	if err != nil {
		t.Fatalf("member token: %v", err)
	}
	return adminTok, memberTok
}

func prefsTestRouter(db *gorm.DB) *gin.Engine {
	r := gin.New()
	r.GET("/prefs", requireAccount(db), handleGetPrefs(db))
	r.PUT("/prefs", requireAccount(db), handlePutPrefs(db))
	r.DELETE("/prefs", requireAccount(db), handleDeletePrefs(db))
	r.PUT("/sys", handleSystemConfigsUpdate(db))
	return r
}

func doPrefsReq(t *testing.T, r *gin.Engine, method, path, token, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	out := map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func dataOf(t *testing.T, out map[string]interface{}) map[string]interface{} {
	t.Helper()
	d, ok := out["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("响应缺少 data: %v", out)
	}
	return d
}

func fieldOf(t *testing.T, d map[string]interface{}, section, field string) string {
	t.Helper()
	m, ok := d[section].(map[string]interface{})
	if !ok {
		t.Fatalf("缺少 %s: %v", section, d)
	}
	return strings.TrimSpace(asString(m[field]))
}

func asString(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return strings.Trim(string(b), `"`)
}

func TestThemePrefsDefaultsAndSystemConfig(t *testing.T) {
	db := newConfigTestDB(t)
	sys := systemThemePrefs(db)
	if sys.DisplayMode != "auto" || sys.FontScale != "1" || sys.BrandColor != "ink" {
		t.Fatalf("默认外观偏好 = %+v，期望 auto/1/ink", sys)
	}
	view := systemConfigView(db)
	if view[sysKeyDisplayMode] != "auto" || view[sysKeyFontScale] != "1" || view[sysKeyBrandColor] != "ink" {
		t.Fatalf("systemConfigView 外观默认值缺失: %v", view)
	}
}

func TestPrefsInheritAndOverride(t *testing.T) {
	db := newChannelTestDB(t)
	adminTok, memberTok := prefsTestTokens(t, db)
	r := prefsTestRouter(db)

	if code, _ := doPrefsReq(t, r, http.MethodGet, "/prefs", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("未登录读偏好应 401，得到 %d", code)
	}

	// 1. 系统改默认：品牌深空青、字号较大、显示暗色
	code, out := doPrefsReq(t, r, http.MethodPut, "/sys", "", `{"items":[{"key":"brand_color","value":"teal"},{"key":"font_scale","value":"1.2"},{"key":"display_mode","value":"dark"}]}`)
	if code != http.StatusOK {
		t.Fatalf("保存系统外观默认失败: %d %v", code, out)
	}
	sysView := dataOf(t, out)
	if sysView["brand_color"] != "teal" || sysView["font_scale"] != "1.2" || sysView["display_mode"] != "dark" {
		t.Fatalf("系统配置未保存: %v", sysView)
	}

	// 2. 未设个人偏好：完全继承系统
	code, out = doPrefsReq(t, r, http.MethodGet, "/prefs", memberTok, "")
	if code != http.StatusOK {
		t.Fatalf("成员读偏好失败: %d", code)
	}
	d := dataOf(t, out)
	if d["has_personal"] != false || fieldOf(t, d, "effective", "brand_color") != "teal" || fieldOf(t, d, "effective", "font_scale") != "1.2" || fieldOf(t, d, "effective", "display_mode") != "dark" {
		t.Fatalf("无个人偏好应完全继承系统: %v", d)
	}
	if fieldOf(t, d, "personal", "brand_color") != "" {
		t.Fatalf("personal 应为空串表示继承: %v", d)
	}

	// 3. 成员只设品牌色：其余字段继续继承
	code, out = doPrefsReq(t, r, http.MethodPut, "/prefs", memberTok, `{"brand_color":"clay"}`)
	if code != http.StatusOK {
		t.Fatalf("成员保存偏好失败: %d %v", code, out)
	}
	d = dataOf(t, out)
	if d["has_personal"] != true || fieldOf(t, d, "personal", "brand_color") != "clay" || fieldOf(t, d, "personal", "font_scale") != "" || fieldOf(t, d, "effective", "brand_color") != "clay" || fieldOf(t, d, "effective", "font_scale") != "1.2" || fieldOf(t, d, "effective", "display_mode") != "dark" {
		t.Fatalf("个人品牌色应覆盖、其余继承: %v", d)
	}

	// 4. 管理员不受成员偏好影响，管理员自己另设字号
	_, out = doPrefsReq(t, r, http.MethodGet, "/prefs", adminTok, "")
	d = dataOf(t, out)
	if fieldOf(t, d, "effective", "brand_color") != "teal" {
		t.Fatalf("管理员不应读到成员的偏好: %v", d)
	}
	code, out = doPrefsReq(t, r, http.MethodPut, "/prefs", adminTok, `{"font_scale":"1.1"}`)
	if code != http.StatusOK {
		t.Fatalf("管理员保存偏好失败: %d %v", code, out)
	}
	d = dataOf(t, out)
	if fieldOf(t, d, "effective", "font_scale") != "1.1" || fieldOf(t, d, "effective", "brand_color") != "teal" {
		t.Fatalf("管理员个人偏好解析错误: %v", d)
	}

	// 5. 再改系统默认：成员品牌色保持个人值，管理员的字号保持个人值
	code, _ = doPrefsReq(t, r, http.MethodPut, "/sys", "", `{"items":[{"key":"brand_color","value":"gold"},{"key":"font_scale","value":"1"}]}`)
	if code != http.StatusOK {
		t.Fatalf("二次保存系统默认失败: %d", code)
	}
	_, out = doPrefsReq(t, r, http.MethodGet, "/prefs", memberTok, "")
	d = dataOf(t, out)
	if fieldOf(t, d, "effective", "brand_color") != "clay" || fieldOf(t, d, "effective", "font_scale") != "1" {
		t.Fatalf("系统改默认后成员个人品牌应保留、字号继承新默认: %v", d)
	}
	_, out = doPrefsReq(t, r, http.MethodGet, "/prefs", adminTok, "")
	d = dataOf(t, out)
	if fieldOf(t, d, "effective", "font_scale") != "1.1" || fieldOf(t, d, "effective", "brand_color") != "gold" {
		t.Fatalf("系统改默认后管理员个人字号应保留、品牌继承新默认: %v", d)
	}

	// 6. 成员清空品牌色：回落系统新默认并删掉个人行
	code, out = doPrefsReq(t, r, http.MethodPut, "/prefs", memberTok, `{"brand_color":""}`)
	if code != http.StatusOK {
		t.Fatalf("清空成员品牌色失败: %d %v", code, out)
	}
	d = dataOf(t, out)
	if d["has_personal"] != false || fieldOf(t, d, "effective", "brand_color") != "gold" {
		t.Fatalf("清空后应继承系统品牌色并删行: %v", d)
	}
	var cnt int64
	db.Model(&UserPref{}).Where("scope = ? AND principal_id = ?", prefScopeMember, 1).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("全部继承后仍残留成员偏好行: %d", cnt)
	}

	// 7. DELETE 重置管理员偏好，回落系统默认
	code, out = doPrefsReq(t, r, http.MethodDelete, "/prefs", adminTok, "")
	if code != http.StatusOK {
		t.Fatalf("重置管理员偏好失败: %d %v", code, out)
	}
	d = dataOf(t, out)
	if d["has_personal"] != false || fieldOf(t, d, "effective", "font_scale") != "1" || fieldOf(t, d, "effective", "brand_color") != "gold" {
		t.Fatalf("重置后应完全继承系统: %v", d)
	}
}

func TestPrefsRejectInvalidValues(t *testing.T) {
	db := newChannelTestDB(t)
	adminTok, _ := prefsTestTokens(t, db)
	r := prefsTestRouter(db)
	for _, body := range []string{
		`{"display_mode":"blue"}`,
		`{"font_scale":"1.5"}`,
		`{"brand_color":"pink"}`,
		`{}`,
	} {
		code, _ := doPrefsReq(t, r, http.MethodPut, "/prefs", adminTok, body)
		if code != http.StatusBadRequest {
			t.Errorf("非法偏好 %s 应 400，得到 %d", body, code)
		}
	}
	code, _ := doPrefsReq(t, r, http.MethodPut, "/sys", "", `{"items":[{"key":"brand_color","value":"pink"}]}`)
	if code != http.StatusBadRequest {
		t.Errorf("非法系统默认品牌色应 400，得到 %d", code)
	}
}
