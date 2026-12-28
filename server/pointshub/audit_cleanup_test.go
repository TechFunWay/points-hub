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
	"gorm.io/gorm"
)

func setupAuditCleanupTest(t *testing.T) (*gorm.DB, string, string) {
	t.Helper()
	db := newConfigTestDB(t)
	if err := sysSet(db, "jwt_secret", "audit-cleanup-test-secret-0123456789"); err != nil {
		t.Fatalf("seed jwt secret: %v", err)
	}
	slot := 1
	super := database.User{Username: "cleanup_super", Password: "x", Role: "admin", Status: 1, AuthVersion: 1, SuperAdminSlot: &slot}
	if err := db.Create(&super).Error; err != nil {
		t.Fatalf("create super: %v", err)
	}
	granted := database.User{Username: "cleanup_granted", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&granted).Error; err != nil {
		t.Fatalf("create granted: %v", err)
	}
	if err := db.Create(&AdminProfile{UserID: granted.ID, Name: "已授权管理员", PermsJSON: `["member.view","audit.view"]`}).Error; err != nil {
		t.Fatalf("create profile: %v", err)
	}
	tok := func(u database.User) string {
		s, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), time.Hour)
		if err != nil {
			t.Fatalf("token %s: %v", u.Username, err)
		}
		return s
	}
	return db, tok(super), tok(granted)
}

func seedAuditCleanupLogs(t *testing.T, db *gorm.DB, times ...time.Time) {
	t.Helper()
	for i, ts := range times {
		row := database.AuditLog{
			UserID:     1,
			Username:   "admin",
			Action:     "pointshub_member_create",
			TargetType: "member",
			TargetID:   uint(i + 1),
			Detail:     "seed-" + string(rune('A'+i)),
			IP:         "127.0.0.1",
			CreatedAt:  ts,
		}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("seed audit log %d: %v", i, err)
		}
	}
}

func newAuditCleanupRouter(db *gorm.DB) *gin.Engine {
	r := gin.New()
	setupAppAdminRoutes(r.Group("/api"), db)
	return r
}

func doAuditCleanup(t *testing.T, r *gin.Engine, method, path, token string, body interface{}) (int, string) {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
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

func cleanupData(t *testing.T, body string) map[string]interface{} {
	t.Helper()
	var wrap struct {
		Code int                    `json:"code"`
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &wrap); err != nil {
		t.Fatalf("decode cleanup response: %v body=%s", err, body)
	}
	if wrap.Code != 0 {
		t.Fatalf("cleanup response code=%d body=%s", wrap.Code, body)
	}
	return wrap.Data
}

func cleanupCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&database.AuditLog{}).Count(&n).Error; err != nil {
		t.Fatalf("count audit logs: %v", err)
	}
	return n
}

func TestAuditCleanupPermissionAndValidation(t *testing.T) {
	db, superTok, grantedTok := setupAuditCleanupTest(t)
	now := time.Now()
	seedAuditCleanupLogs(t, db, now.Add(-time.Hour), now.Add(-2*time.Hour), now.Add(-3*time.Hour))
	r := newAuditCleanupRouter(db)
	path := "/api/pointshub/admin/audit-logs/cleanup"

	// 普通管理员即使有 audit.view 也不能清理。
	code, body := doAuditCleanup(t, r, http.MethodPost, path, grantedTok, map[string]interface{}{"mode": "all"})
	if code != http.StatusForbidden || !strings.Contains(body, "只有超级管理员可以清理审计记录") {
		t.Fatalf("授权管理员清理应 403，实际 %d: %s", code, body)
	}
	if got := cleanupCount(t, db); got != 3 {
		t.Fatalf("403 后审计记录不应变化，实际 %d", got)
	}

	// 预览只统计，不删除也不写清理审计。
	code, body = doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "all", "dry_run": true})
	if code != http.StatusOK {
		t.Fatalf("预览失败: %d %s", code, body)
	}
	data := cleanupData(t, body)
	if data["matched"].(float64) != 3 || data["total_before"].(float64) != 3 || data["total_after"].(float64) != 0 {
		t.Fatalf("预览统计不正确: %v", data)
	}
	if got := cleanupCount(t, db); got != 3 {
		t.Fatalf("预览后审计记录不应变化，实际 %d", got)
	}

	// 非法参数逐项拦截。
	badBodies := []map[string]interface{}{
		{"mode": "unknown"},
		{"mode": "range", "start_date": "2026-12-10", "end_date": ""},
		{"mode": "range", "start_date": "2026-13-40", "end_date": "2026-12-10"},
		{"mode": "range", "start_date": "2026-12-10", "end_date": "2026-12-01"},
		{"mode": "keep_days", "days": 0},
		{"mode": "keep_days", "days": 40000},
		{"mode": "keep_count", "keep": -1},
	}
	for _, req := range badBodies {
		code, body = doAuditCleanup(t, r, http.MethodPost, path, superTok, req)
		if code != http.StatusBadRequest {
			t.Fatalf("非法参数 %v 应 400，实际 %d: %s", req, code, body)
		}
	}
}

func TestAuditCleanupKeepDaysAndRange(t *testing.T) {
	t.Run("keep_days", func(t *testing.T) {
		db, superTok, _ := setupAuditCleanupTest(t)
		now := time.Now()
		seedAuditCleanupLogs(t, db, now.AddDate(0, 0, -60), now.AddDate(0, 0, -45), now.AddDate(0, 0, -10), now.AddDate(0, 0, -2), now.Add(-time.Hour))
		r := newAuditCleanupRouter(db)
		path := "/api/pointshub/admin/audit-logs/cleanup"

		code, body := doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "keep_days", "days": 30, "dry_run": true})
		if code != http.StatusOK {
			t.Fatalf("保留天数预览失败: %d %s", code, body)
		}
		data := cleanupData(t, body)
		if data["matched"].(float64) != 2 || data["total_before"].(float64) != 5 {
			t.Fatalf("保留 30 天预览应命中 2 条: %v", data)
		}

		code, body = doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "keep_days", "days": 30})
		if code != http.StatusOK {
			t.Fatalf("按保留天数清理失败: %d %s", code, body)
		}
		data = cleanupData(t, body)
		if data["deleted"].(float64) != 2 || data["total_after"].(float64) != 4 {
			t.Fatalf("保留 30 天应删除 2 条并新增 1 条清理记录，剩余 4 条: %v", data)
		}
		var rows []database.AuditLog
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			t.Fatalf("read rows: %v", err)
		}
		if len(rows) != 4 || rows[0].Detail != "seed-C" || rows[1].Detail != "seed-D" || rows[2].Detail != "seed-E" {
			t.Fatalf("剩余记录不符合预期: %+v", rows)
		}
		last := rows[3]
		if last.Action != "pointshub_audit_cleanup" || last.TargetType != "audit_log" || !strings.Contains(last.Detail, "保留最近 30 天审计记录，删除 2 条") {
			t.Fatalf("清理审计记录不正确: %+v", last)
		}
	})

	t.Run("range", func(t *testing.T) {
		db, superTok, _ := setupAuditCleanupTest(t)
		now := time.Now()
		day1 := now.AddDate(0, 0, -10)
		day2 := now.AddDate(0, 0, -5)
		seedAuditCleanupLogs(t, db, day1.Add(-time.Hour), day1.Add(time.Hour), day2.Add(-time.Hour), day2.Add(time.Hour), now.Add(-time.Hour))
		r := newAuditCleanupRouter(db)
		path := "/api/pointshub/admin/audit-logs/cleanup"

		start := day1.Format("2006-01-02")
		end := day1.Format("2006-01-02")
		code, body := doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "range", "start_date": start, "end_date": end})
		if code != http.StatusOK {
			t.Fatalf("按时间段清理失败: %d %s", code, body)
		}
		data := cleanupData(t, body)
		if data["deleted"].(float64) != 2 || data["total_after"].(float64) != 4 {
			t.Fatalf("按时间段应删除当天 2 条并新增 1 条清理记录: %v", data)
		}
		var rows []database.AuditLog
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			t.Fatalf("read rows: %v", err)
		}
		if len(rows) != 4 || rows[0].Detail != "seed-C" || rows[1].Detail != "seed-D" || rows[2].Detail != "seed-E" {
			t.Fatalf("时间段之外记录应保留: %+v", rows)
		}
		if !strings.Contains(rows[3].Detail, "按时间段清理审计记录（"+start+" 至 "+end+"），删除 2 条") {
			t.Fatalf("清理审计详情不正确: %+v", rows[3])
		}
	})
}

func TestAuditCleanupKeepCountAndAll(t *testing.T) {
	t.Run("keep_count", func(t *testing.T) {
		db, superTok, _ := setupAuditCleanupTest(t)
		now := time.Now()
		seedAuditCleanupLogs(t, db, now.Add(-6*time.Hour), now.Add(-5*time.Hour), now.Add(-4*time.Hour), now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour))
		r := newAuditCleanupRouter(db)
		path := "/api/pointshub/admin/audit-logs/cleanup"

		code, body := doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "keep_count", "keep": 2})
		if code != http.StatusOK {
			t.Fatalf("保留条数清理失败: %d %s", code, body)
		}
		data := cleanupData(t, body)
		if data["deleted"].(float64) != 4 || data["total_after"].(float64) != 3 {
			t.Fatalf("保留最近 2 条应删除 4 条并新增 1 条清理记录: %v", data)
		}
		var rows []database.AuditLog
		if err := db.Order("id ASC").Find(&rows).Error; err != nil {
			t.Fatalf("read rows: %v", err)
		}
		if len(rows) != 3 || rows[0].Detail != "seed-E" || rows[1].Detail != "seed-F" || rows[2].Action != "pointshub_audit_cleanup" {
			t.Fatalf("保留最近 2 条结果不正确: %+v", rows)
		}
		if !strings.Contains(rows[2].Detail, "保留最近 2 条审计记录，删除 4 条") {
			t.Fatalf("清理审计详情不正确: %+v", rows[2])
		}

		// 保留条数大于等于现有数量时不删除，也不新增清理审计。
		code, body = doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "keep_count", "keep": 10})
		if code != http.StatusOK {
			t.Fatalf("保留条数不删除场景失败: %d %s", code, body)
		}
		data = cleanupData(t, body)
		if data["deleted"].(float64) != 0 || data["total_after"].(float64) != 3 {
			t.Fatalf("保留 10 条不应删除: %v", data)
		}

		// 填 0 等价于清空全部。
		code, body = doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "keep_count", "keep": 0})
		if code != http.StatusOK {
			t.Fatalf("保留 0 条清理失败: %d %s", code, body)
		}
		data = cleanupData(t, body)
		if data["deleted"].(float64) != 3 || data["total_after"].(float64) != 1 {
			t.Fatalf("保留 0 条应清空并留 1 条清理记录: %v", data)
		}
	})

	t.Run("all", func(t *testing.T) {
		db, superTok, _ := setupAuditCleanupTest(t)
		now := time.Now()
		seedAuditCleanupLogs(t, db, now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour))
		r := newAuditCleanupRouter(db)
		path := "/api/pointshub/admin/audit-logs/cleanup"

		code, body := doAuditCleanup(t, r, http.MethodPost, path, superTok, map[string]interface{}{"mode": "all"})
		if code != http.StatusOK {
			t.Fatalf("一键清空失败: %d %s", code, body)
		}
		data := cleanupData(t, body)
		if data["deleted"].(float64) != 3 || data["total_after"].(float64) != 1 {
			t.Fatalf("一键清空应删除 3 条并保留 1 条清理记录: %v", data)
		}
		var rows []database.AuditLog
		if err := db.Find(&rows).Error; err != nil {
			t.Fatalf("read rows: %v", err)
		}
		if len(rows) != 1 || rows[0].Action != "pointshub_audit_cleanup" || !strings.Contains(rows[0].Detail, "清空全部审计记录，删除 3 条") {
			t.Fatalf("一键清空后仅应保留清理审计: %+v", rows)
		}
		// 列表接口把清理动作翻译成可读中文。
		code, body = doAuditCleanup(t, r, http.MethodGet, "/api/pointshub/admin/audit-logs", superTok, nil)
		if code != http.StatusOK || !strings.Contains(body, "清理审计记录") || !strings.Contains(body, "审计记录") {
			t.Fatalf("审计列表未展示可读清理记录: %d %s", code, body)
		}
	})
}
