package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
)

func TestBackupOnlySuperAdmin(t *testing.T) {
	config.C.DataDir = t.TempDir()
	db := newConfigTestDB(t)
	if err := sysSet(db, "jwt_secret", "backup-super-test-secret-0123456789"); err != nil {
		t.Fatalf("seed jwt secret: %v", err)
	}

	slot := 1
	super := database.User{Username: "backup_super", Password: "x", Role: "admin", Status: 1, AuthVersion: 1, SuperAdminSlot: &slot}
	if err := db.Create(&super).Error; err != nil {
		t.Fatalf("create super: %v", err)
	}
	limited := database.User{Username: "backup_limited", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&limited).Error; err != nil {
		t.Fatalf("create limited: %v", err)
	}
	// 旧版本可能把 backup.manage 授给普通管理员：必须被拒绝，且升级迁移会清掉它。
	if err := db.Create(&AdminProfile{UserID: limited.ID, Name: "受限管理员", PermsJSON: `["member.view","backup.manage"]`}).Error; err != nil {
		t.Fatalf("create profile: %v", err)
	}
	plain := database.User{Username: "backup_plain", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&plain).Error; err != nil {
		t.Fatalf("create plain: %v", err)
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
	do := func(method, path, token string) (int, map[string]interface{}) {
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		out := map[string]interface{}{}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	if code, out := do(http.MethodGet, "/api/pointshub/admin/backup-dir", tok(super)); code != http.StatusOK {
		t.Fatalf("超级管理员访问备份目录应 200，实际 %d: %v", code, out)
	}
	for _, u := range []database.User{limited, plain} {
		for _, path := range []string{"/api/pointshub/admin/backup-dir", "/api/pointshub/admin/backups"} {
			code, out := do(http.MethodGet, path, tok(u))
			if code != http.StatusForbidden {
				t.Fatalf("%s 访问 %s 应 403，实际 %d: %v", u.Username, path, code, out)
			}
			if u.ID == limited.ID && out["message"] != "只有超级管理员可以使用备份与恢复功能" {
				t.Fatalf("受限管理员访问备份接口提示不对: %v", out["message"])
			}
		}
	}

	// 管理员权限页不再提供「备份与恢复」勾选项。
	code, out := do(http.MethodGet, "/api/pointshub/admin/users", tok(super))
	if code != http.StatusOK {
		t.Fatalf("超级管理员读取账号列表应 200，实际 %d: %v", code, out)
	}
	data, _ := out["data"].(map[string]interface{})
	perms, _ := data["perms"].([]interface{})
	for _, p := range perms {
		pm, _ := p.(map[string]interface{})
		if pm["key"] == "backup.manage" {
			t.Fatalf("管理员权限列表不应再出现 backup.manage: %v", perms)
		}
	}

	// 升级迁移清掉旧数据里的 backup.manage，保留其他权限。
	if err := stripRetiredAdminPerms(db); err != nil {
		t.Fatalf("stripRetiredAdminPerms: %v", err)
	}
	var got AdminProfile
	if err := db.Where("user_id = ?", limited.ID).First(&got).Error; err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	ps := permsOf(got)
	if len(ps) != 1 || ps[0] != "member.view" {
		t.Fatalf("迁移后权限 = %v，期望仅 member.view", ps)
	}
}
