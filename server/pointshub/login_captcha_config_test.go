package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// newConfigTestDB 起一个临时 SQLite：底座核心表 + 业务配置表 + 本应用模型（init 里已注册）。
func newConfigTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := businessconfig.Migrate(db); err != nil {
		t.Fatalf("business config migrate: %v", err)
	}
	return db
}

// newTestCaptcha 直接写一条验证码挑战，免走画图链路。
func newTestCaptcha(t *testing.T, db *gorm.DB, code string) *LoginCaptcha {
	t.Helper()
	salt := randomSalt()
	row := LoginCaptcha{
		Scene:     captchaScene,
		CodeHash:  hashCode(salt, code),
		Salt:      salt,
		ExpiresAt: time.Now().Add(captchaTTL),
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("create captcha: %v", err)
	}
	return &row
}

func TestLoginCaptchaRequiredDefaultsOn(t *testing.T) {
	db := newConfigTestDB(t)
	if !loginCaptchaRequired(db) {
		t.Fatal("缺行时必须默认需要验证码，否则升级后老用户被静默放宽校验")
	}
	view := systemConfigView(db)
	if got := view[sysKeyLoginCaptcha]; got != true {
		t.Fatalf("systemConfigView 默认值 = %v，期望 true", got)
	}
}

func TestSysBoolParsesValuesAndIgnoresDirtyData(t *testing.T) {
	db := newConfigTestDB(t)
	cases := []struct {
		raw  string
		def  bool
		want bool
	}{
		{"true", false, true}, {"false", true, false},
		{"1", false, true}, {"0", true, false},
		{"TRUE", false, true}, {"  On  ", false, true}, {"off", true, false},
		{"\"开\"", true, true}, {"", false, false}, {"随便写的", true, true},
	}
	for _, tc := range cases {
		if err := sysSet(db, sysKeyLoginCaptcha, tc.raw); err != nil {
			t.Fatalf("sysSet(%q): %v", tc.raw, err)
		}
		if got := sysBool(db, sysKeyLoginCaptcha, tc.def); got != tc.want {
			t.Errorf("sysBool(%q, def=%v) = %v，期望 %v", tc.raw, tc.def, got, tc.want)
		}
	}
}

func TestVerifyCaptchaEnforcesThenSkipsByConfig(t *testing.T) {
	db := newConfigTestDB(t)

	// 开关默认开：缺验证码、验证码错误、正确验证码三种路径都要按老行为处理。
	if msg := verifyCaptcha(db, 0, "", true); msg != "请先获取图形验证码" {
		t.Fatalf("缺验证码提示 = %q", msg)
	}
	bad := newTestCaptcha(t, db, "ACDE")
	if msg := verifyCaptcha(db, bad.ID, "XXXX", true); msg != "验证码不正确" {
		t.Fatalf("错码提示 = %q", msg)
	}
	var attempts int
	db.Model(&LoginCaptcha{}).Where("id = ?", bad.ID).Select("attempts").Scan(&attempts)
	if attempts != 1 {
		t.Fatalf("错码后 attempts = %d，期望 1", attempts)
	}
	good := newTestCaptcha(t, db, "ACDE")
	if msg := verifyCaptcha(db, good.ID, "acde", true); msg != "" {
		t.Fatalf("正确验证码不该报错，得到 %q", msg)
	}
	if msg := verifyCaptcha(db, good.ID, "acde", true); msg != "验证码已使用，请换一张" {
		t.Fatalf("一次性消费失效，得到 %q", msg)
	}

	// 系统配置关掉后：不提交验证码也放行，残留的错误验证码一并忽略。
	if err := sysSet(db, sysKeyLoginCaptcha, "false"); err != nil {
		t.Fatalf("sysSet: %v", err)
	}
	if loginCaptchaRequired(db) {
		t.Fatal("关掉开关后 loginCaptchaRequired 仍为 true")
	}
	if msg := verifyCaptcha(db, 0, "", true); msg != "" {
		t.Fatalf("关闭开关后仍要求验证码：%q", msg)
	}
	stale := newTestCaptcha(t, db, "FGHK")
	if msg := verifyCaptcha(db, stale.ID, "ZZZZ", true); msg != "" {
		t.Fatalf("关闭开关后残留验证码被拦：%q", msg)
	}
	if msg := verifyCaptcha(db, stale.ID, "", false); msg != "" {
		t.Fatalf("扫码令牌入口被拦：%q", msg)
	}

	// 再打开开关：恢复校验，且上一条残留验证码依旧可用（未被消费）。
	if err := sysSet(db, sysKeyLoginCaptcha, "true"); err != nil {
		t.Fatalf("sysSet: %v", err)
	}
	if msg := verifyCaptcha(db, 0, "", true); msg != "请先获取图形验证码" {
		t.Fatalf("重新开启后未恢复校验：%q", msg)
	}
	if msg := verifyCaptcha(db, stale.ID, "fghk", true); msg != "" {
		t.Fatalf("重新开启后有效验证码不可用：%q", msg)
	}
}

func putSystemConfigs(t *testing.T, db *gorm.DB, body string) *httptest.ResponseRecorder {
	t.Helper()
	g := gin.New()
	g.PUT("/system-configs", handleSystemConfigsUpdate(db))
	req := httptest.NewRequest(http.MethodPut, "/system-configs", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	g.ServeHTTP(w, req)
	return w
}

func TestSystemConfigsUpdateAcceptsCaptchaSwitch(t *testing.T) {
	db := newConfigTestDB(t)
	w := putSystemConfigs(t, db, `{"items":[{"key":"login_captcha_required","value":false}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("关闭验证码应保存成功，实际 %d %s", w.Code, w.Body.String())
	}
	if loginCaptchaRequired(db) {
		t.Fatal("保存后开关未生效")
	}
	if got := sysGet(db, sysKeyLoginCaptcha, ""); got != "false" {
		t.Fatalf("落库值 = %q，期望 false", got)
	}
	var payload struct {
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if payload.Data[sysKeyLoginCaptcha] != false {
		t.Fatalf("响应回显 = %v，期望 false", payload.Data[sysKeyLoginCaptcha])
	}

	// 字符串写法也接（前端可能传 "true"），并在回显里归一成布尔。
	w = putSystemConfigs(t, db, `{"items":[{"key":"login_captcha_required","value":"true"}]}`)
	if w.Code != http.StatusOK || !loginCaptchaRequired(db) {
		t.Fatalf("字符串 true 未生效：%d %s", w.Code, w.Body.String())
	}
}

func TestSystemConfigsUpdateRejectsNonBoolSwitch(t *testing.T) {
	db := newConfigTestDB(t)
	for _, body := range []string{
		`{"items":[{"key":"login_captcha_required","value":"开"}]}`,
		`{"items":[{"key":"login_captcha_required","value":1}]}`,
		`{"items":[{"key":"login_captcha_required","value":null}]}`,
	} {
		w := putSystemConfigs(t, db, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("非法值 %s 应返回 400，实际 %d", body, w.Code)
		}
		if got := sysGet(db, sysKeyLoginCaptcha, "<未落库>"); got != "<未落库>" {
			t.Fatalf("非法值 %s 不该落库，实际 %q", body, got)
		}
	}
}

func TestPublicTemplateExposesCaptchaSwitch(t *testing.T) {
	db := newConfigTestDB(t)
	g := gin.New()
	g.GET("/public/template", handlePublicTemplate(db))
	call := func() map[string]interface{} {
		req := httptest.NewRequest(http.MethodGet, "/public/template", nil)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("公开配置应 200，实际 %d", w.Code)
		}
		var payload struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatalf("解析响应: %v", err)
		}
		return payload.Data
	}
	if call()["login_captcha_required"] != true {
		t.Fatal("公开配置默认应报告需要验证码")
	}
	if err := sysSet(db, sysKeyLoginCaptcha, "false"); err != nil {
		t.Fatalf("sysSet: %v", err)
	}
	if call()["login_captcha_required"] != false {
		t.Fatal("关闭后公开配置未同步，前端会继续画验证码框")
	}
}
