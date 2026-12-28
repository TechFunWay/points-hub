package pointshub

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/database"
)

func TestAuditRetentionSystemConfigAutoCleanup(t *testing.T) {
	db, superTok, _ := setupAuditCleanupTest(t)
	now := time.Now()
	seedAuditCleanupLogs(t, db,
		now.AddDate(0, 0, -40),
		now.AddDate(0, 0, -20),
		now.Add(-2*time.Hour),
		now.Add(-time.Hour),
		now.Add(-time.Minute),
	)
	r := newAuditCleanupRouter(db)
	path := "/api/pointshub/admin/system-configs"

	// 未配置时默认沿用原有日志保留天数 30 天，条数不限制。
	code, body := doAuditCleanup(t, r, http.MethodGet, path, superTok, nil)
	if code != http.StatusOK {
		t.Fatalf("GET system configs = %d: %s", code, body)
	}
	view := cleanupData(t, body)
	if view["audit_retention_days"] != float64(30) || view["audit_retention_count"] != float64(0) {
		t.Fatalf("默认审计保留配置不符：days=%v count=%v", view["audit_retention_days"], view["audit_retention_count"])
	}

	// 参数校验：负数、小数都必须拒绝，不能静默截断成整数。
	for _, tc := range []struct {
		key   string
		value interface{}
		want  string
	}{
		{"audit_retention_days", -1, "审计记录保留天数"},
		{"audit_retention_count", -1, "审计记录保留条数"},
		{"audit_retention_days", 1.5, "审计记录保留天数"},
		{"audit_retention_count", "10", "审计记录保留条数"},
	} {
		code, body = doAuditCleanup(t, r, http.MethodPut, path, superTok, map[string]interface{}{
			"items": []map[string]interface{}{{"key": tc.key, "value": tc.value}},
		})
		if code != http.StatusBadRequest || !strings.Contains(body, tc.want) {
			t.Fatalf("非法配置 %s=%v 应返回 400，实际 %d: %s", tc.key, tc.value, code, body)
		}
	}

	// 保存保留 30 天 + 最近 2 条后立即自动清理：40/20 天前被天数删除，
	// 再按条数只留下最新 2 条（本次配置审计与最近一条业务审计）。
	code, body = doAuditCleanup(t, r, http.MethodPut, path, superTok, map[string]interface{}{
		"items": []map[string]interface{}{
			{"key": "audit_retention_days", "value": 30},
			{"key": "audit_retention_count", "value": 2},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT audit retention = %d: %s", code, body)
	}
	view = cleanupData(t, body)
	if view["audit_retention_days"] != float64(30) || view["audit_retention_count"] != float64(2) {
		t.Fatalf("保存后配置回读不符：days=%v count=%v", view["audit_retention_days"], view["audit_retention_count"])
	}
	var rows []database.AuditLog
	if err := db.Order("id DESC").Find(&rows).Error; err != nil {
		t.Fatalf("list audit logs: %v", err)
	}
	if len(rows) != 2 || rows[0].Action != "pointshub_system_config_update" || rows[1].Detail != "seed-E" {
		t.Fatalf("自动清理后应只剩最新 2 条，实际 %d 条：%+v", len(rows), rows)
	}

	// 天数与条数都填 0 表示永久保留且不限制条数，不再自动删除。
	code, body = doAuditCleanup(t, r, http.MethodPut, path, superTok, map[string]interface{}{
		"items": []map[string]interface{}{
			{"key": "audit_retention_days", "value": 0},
			{"key": "audit_retention_count", "value": 0},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT unlimited retention = %d: %s", code, body)
	}
	if got := cleanupCount(t, db); got != 3 {
		t.Fatalf("0 表示不限制时不应删除记录，当前 %d 条（原 2 条 + 本次配置审计 1 条）", got)
	}

	// 再把天数收紧到 30 天：0 条数限制下只按时间清理，新写入的旧记录也会被立即清掉。
	if err := db.Create(&database.AuditLog{Action: "very_old", Detail: "old-again", CreatedAt: now.AddDate(0, 0, -45)}).Error; err != nil {
		t.Fatal(err)
	}
	code, body = doAuditCleanup(t, r, http.MethodPut, path, superTok, map[string]interface{}{
		"items": []map[string]interface{}{{"key": "audit_retention_days", "value": 30}},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT days retention = %d: %s", code, body)
	}
	var oldCount int64
	if err := db.Model(&database.AuditLog{}).Where("action = ?", "very_old").Count(&oldCount).Error; err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 {
		t.Fatalf("超出 30 天的旧审计应自动删除，实际还剩 %d 条", oldCount)
	}
}
