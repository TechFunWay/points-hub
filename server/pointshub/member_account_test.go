package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 成员端飞牛登录：未绑定时跳过建号，落一条只含飞牛 id 的成员记录直接进；
// 再次登录走同一条记录（不再重复建）。
func TestMemberFnOSLoginSkipsAccountCreation(t *testing.T) {
	db := newChannelTestDB(t)
	_ = sysSet(db, "allow_register", "true")
	old := config.C.GatewayPrefix
	config.C.GatewayPrefix = "/app/techfunway-points-hub"
	defer func() { config.C.GatewayPrefix = old }()

	router := gin.New()
	router.POST("/member/fnos-login", handleMemberFnOSLogin(db))
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/member/fnos-login", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(user.MarkFnOSGateway(req.Context()))
		req.Header.Set("X-Trim-Userid", "5001")
		req.Header.Set("X-Trim-Username", "nasguy")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	w := call()
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Data struct {
			Token       string `json:"token"`
			Provisioned bool   `json:"provisioned"`
			Notice      string `json:"notice"`
			Member      struct {
				Code  string  `json:"code"`
				Name  string  `json:"name"`
				Email *string `json:"email"`
			} `json:"member"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Token == "" || !body.Data.Provisioned {
		t.Fatalf("skip provisioning did not happen: %s", w.Body.String())
	}
	if !strings.HasPrefix(body.Data.Member.Code, "F") || body.Data.Member.Name != "nasguy" {
		t.Fatalf("unexpected provisioned member: %+v", body.Data.Member)
	}

	w2 := call()
	if w2.Code != http.StatusOK {
		t.Fatalf("second login status=%d", w2.Code)
	}
	var body2 struct {
		Data struct {
			Provisioned bool `json:"provisioned"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &body2)
	if body2.Data.Provisioned {
		t.Fatal("second login should reuse the existing member, not provision again")
	}
	var n int64
	db.Model(&Member{}).Where("fn_os_user_id = ?", 5001).Count(&n)
	if n != 1 {
		t.Fatalf("fnos member count = %d, want 1", n)
	}

	// 直连（无网关标记）必须 404，不暴露这条路由。
	req := httptest.NewRequest(http.MethodPost, "/member/fnos-login", strings.NewReader("{}"))
	w3 := httptest.NewRecorder()
	router.ServeHTTP(w3, req)
	if w3.Code != http.StatusNotFound {
		t.Fatalf("direct member fnos-login status = %d, want 404", w3.Code)
	}
}

// 关闭注册时，未绑定的飞牛账号不能自动开成员账号（也不再给「跳过」机会）。
func TestMemberFnOSLoginBlockedWhenRegisterClosed(t *testing.T) {
	db := newChannelTestDB(t)
	_ = sysSet(db, "allow_register", "false")
	rt := gin.New()
	rt.POST("/member/fnos-login", handleMemberFnOSLogin(db))
	req := httptest.NewRequest(http.MethodPost, "/member/fnos-login", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(user.MarkFnOSGateway(req.Context()))
	req.Header.Set("X-Trim-Userid", "5002")
	req.Header.Set("X-Trim-Username", "blocked-nas")
	w := httptest.NewRecorder()
	rt.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "未开放注册功能") {
		t.Fatalf("closed-register status=%d body=%s", w.Code, w.Body.String())
	}
	var n int64
	db.Model(&Member{}).Where("fn_os_user_id = ?", 5002).Count(&n)
	if n != 0 {
		t.Fatalf("closed register still created %d member(s)", n)
	}
}

// 成员自助设置账号后，可以用 邮箱 / 手机号 登录。
func TestMemberAccountSettingsAndContactLogin(t *testing.T) {
	db := newChannelTestDB(t)
	m := Member{Code: "B001", Name: "李四", Status: "active", Credential: "654321", PersonalToken: "PTTESTTOKEN000000000000000000BB"}
	db.Create(&m)

	router := gin.New()
	router.PUT("/account", func(c *gin.Context) {
		var mm Member
		db.First(&mm, m.ID)
		c.Set("member", &mm)
		handleMyAccount(db)(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/account", strings.NewReader(`{"account":"lisi","password":"Lisi12345","email":"LiSi@Example.com","phone":"131-0013-1000"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("account update status=%d body=%s", w.Code, w.Body.String())
	}
	for _, cred := range []string{"lisi", "lisi@example.com", "13100131000"} {
		if got, ok := findPasswordLoginMember(db, "account_password", cred); !ok || got.ID != m.ID {
			t.Fatalf("member lookup by %q failed", cred)
		}
	}
}

var _ = gorm.ErrRecordNotFound
