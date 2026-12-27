package pointshub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
)

func TestAuditLogsSuperAndGrantedAdmin(t *testing.T) {
	db := newConfigTestDB(t)
	if err := sysSet(db, "jwt_secret", "audit-logs-test-secret-0123456789"); err != nil {
		t.Fatalf("seed jwt secret: %v", err)
	}
	slot := 1
	super := database.User{Username: "audit_super", Password: "x", Role: "admin", Status: 1, AuthVersion: 1, SuperAdminSlot: &slot}
	if err := db.Create(&super).Error; err != nil {
		t.Fatalf("create super: %v", err)
	}
	limited := database.User{Username: "audit_limited", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&limited).Error; err != nil {
		t.Fatalf("create limited: %v", err)
	}
	if err := db.Create(&AdminProfile{UserID: limited.ID, Name: "未授权管理员", PermsJSON: `["member.view"]`}).Error; err != nil {
		t.Fatalf("create profile: %v", err)
	}
	granted := database.User{Username: "audit_granted", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&granted).Error; err != nil {
		t.Fatalf("create granted: %v", err)
	}
	if err := db.Create(&AdminProfile{UserID: granted.ID, Name: "已授权管理员", PermsJSON: `["member.view","audit.view"]`}).Error; err != nil {
		t.Fatalf("create granted profile: %v", err)
	}
	m := Member{Code: "AUD001", Name: "审计成员", Status: "active", Credential: "111222", PersonalToken: "PTAUDITTEST000000000000000000001"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}
	seed := database.AuditLog{UserID: super.ID, Username: super.Username, Action: "pointshub_member_create", TargetType: "member", TargetID: m.ID, Detail: "新增成员 审计成员（AUD001）", IP: "127.0.0.1", CreatedAt: time.Now()}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed audit log: %v", err)
	}

	tok := func(u database.User) string {
		s, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), time.Hour)
		if err != nil {
			t.Fatalf("token %s: %v", u.Username, err)
		}
		return s
	}
	r := gin.New()
	setupAppAdminRoutes(r.Group("/api"), db)
	do := func(method, path, token string, body []byte) (int, string) {
		var rd *bytes.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		} else {
			rd = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rd)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	// 超级管理员默认可看，并能看到可读的操作名与详情。
	code, body := do(http.MethodGet, "/api/pointshub/admin/audit-logs?q=AUD001", tok(super), nil)
	if code != http.StatusOK || !strings.Contains(body, "新增成员") || !strings.Contains(body, "审计成员（AUD001）") {
		t.Fatalf("超管查询审计记录失败: status=%d body=%s", code, body)
	}
	// 普通管理员未获授权时不可看、不可导出。
	for _, path := range []string{"/api/pointshub/admin/audit-logs", "/api/pointshub/admin/audit-logs/export"} {
		code, body = do(http.MethodGet, path, tok(limited), nil)
		if code != http.StatusForbidden {
			t.Fatalf("未授权管理员访问 %s 应 403，实际 %d: %s", path, code, body)
		}
	}
	// 超管在管理员权限接口返回的权限项里包含「查看审计记录」。
	code, body = do(http.MethodGet, "/api/pointshub/admin/users", tok(super), nil)
	if code != http.StatusOK || !strings.Contains(body, "audit.view") || !strings.Contains(body, "查看审计记录") {
		t.Fatalf("管理员权限项缺少 audit.view: status=%d body=%s", code, body)
	}
	// 授权后可看，也可导出 CSV；搜索条件同样生效。
	code, body = do(http.MethodGet, "/api/pointshub/admin/audit-logs?q=不存在的关键词", tok(granted), nil)
	if code != http.StatusOK || !strings.Contains(body, `"total":0`) {
		t.Fatalf("授权管理员搜索应返回空列表: status=%d body=%s", code, body)
	}
	code, body = do(http.MethodGet, "/api/pointshub/admin/audit-logs/export?q=AUD001", tok(granted), nil)
	if code != http.StatusOK || !strings.Contains(body, "新增成员") || !strings.Contains(body, "操作人") {
		t.Fatalf("授权管理员导出审计记录失败: status=%d body=%s", code, body)
	}
	// 授权管理员能看到对应菜单项（通过 profile 权限判断）。
	if !hasPerm(AdminProfile{UserID: granted.ID, PermsJSON: `["member.view","audit.view"]`}, "audit.view") {
		t.Fatal("已授权管理员应具备 audit.view")
	}
}

func TestLedgerMutationWritesReadableAuditLog(t *testing.T) {
	db := newConfigTestDB(t)
	if err := sysSet(db, "jwt_secret", "audit-ledger-test-secret-0123456789"); err != nil {
		t.Fatalf("seed jwt secret: %v", err)
	}
	u := database.User{Username: "audit_operator", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := db.Create(&AdminProfile{UserID: u.ID, Name: "录入员", PermsJSON: `["ledger.write"]`}).Error; err != nil {
		t.Fatalf("create profile: %v", err)
	}
	m := Member{Code: "AUD002", Name: "积分成员", Status: "active", Credential: "111223", PersonalToken: "PTAUDITTEST000000000000000000002"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}
	token, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), time.Hour)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	r := gin.New()
	setupAppAdminRoutes(r.Group("/api"), db)
	payload, _ := json.Marshal(map[string]interface{}{"member_id": m.ID, "reward": true, "amount": 8, "category": "奖励加分", "reason": "测试录入"})
	req := httptest.NewRequest(http.MethodPost, "/api/pointshub/admin/ledger", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("录入积分失败: status=%d body=%s", w.Code, w.Body.String())
	}
	var logs []database.AuditLog
	if err := db.Where("action = ?", "pointshub_ledger_create").Find(&logs).Error; err != nil || len(logs) != 1 {
		t.Fatalf("应写入一条可读积分审计日志: err=%v count=%d", err, len(logs))
	}
	got := logs[0]
	if got.Username != "audit_operator" || got.TargetType != "ledger" || got.TargetID == 0 || !strings.Contains(got.Detail, "积分成员（AUD002）") || !strings.Contains(got.Detail, "+8") || !strings.Contains(got.Detail, "测试录入") {
		t.Fatalf("积分审计日志内容不完整: %+v", got)
	}
}
