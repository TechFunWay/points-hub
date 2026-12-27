package pointshub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
)

// 管理员登录后直接设新密码，不再要求当前密码（飞牛登录账号可能不知道原密码）。
func TestAdminPasswordChangeWithoutOldPassword(t *testing.T) {
	db := newChannelTestDB(t)
	var u database.User
	if err := db.Where("username = ?", "boss").First(&u).Error; err != nil {
		t.Fatalf("load admin: %v", err)
	}
	router := gin.New()
	router.PUT("/profile/password", func(c *gin.Context) {
		c.Set("userID", u.ID)
		handleAdminPassword(db)(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/profile/password", strings.NewReader(`{"new_password":"Brandnew123"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatalf("change password status=%d body=%s", w.Code, w.Body.String())
	}
	var got database.User
	if err := db.First(&got, u.ID).Error; err != nil {
		t.Fatalf("reload admin: %v", err)
	}
	if !auth.VerifyPassword(got.Password, "Brandnew123") {
		t.Fatal("new password was not saved")
	}
}

// 成员登录自助改密码同样不再强制原密码。
func TestMemberPasswordChangeWithoutOldPassword(t *testing.T) {
	db := newChannelTestDB(t)
	var m Member
	if err := db.Where("code = ?", "A001").First(&m).Error; err != nil {
		t.Fatalf("load member: %v", err)
	}
	router := gin.New()
	router.PUT("/account", func(c *gin.Context) {
		c.Set("member", &m)
		handleMyAccount(db)(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/account", strings.NewReader(`{"password":"Brandnew123"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":0`) {
		t.Fatalf("member change password status=%d body=%s", w.Code, w.Body.String())
	}
	var got Member
	if err := db.First(&got, m.ID).Error; err != nil {
		t.Fatalf("reload member: %v", err)
	}
	if !auth.VerifyPassword(got.PasswordHash, "Brandnew123") {
		t.Fatal("member new password was not saved")
	}
}
