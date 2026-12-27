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
)

func TestBigScreenLinkAndData(t *testing.T) {
	db := newChannelTestDB(t)
	var super database.User
	if err := db.Where("username = ?", "boss").First(&super).Error; err != nil {
		t.Fatalf("load super admin: %v", err)
	}
	var m1 Member
	if err := db.Where("code = ?", "A001").First(&m1).Error; err != nil {
		t.Fatalf("load member: %v", err)
	}
	now := time.Now()
	if err := db.Create(&Ledger{MemberID: m1.ID, Delta: 10, Category: "奖励加分", Reason: "大屏测试加分", Source: "admin_manual", OccurredAt: now}).Error; err != nil {
		t.Fatalf("create ledger: %v", err)
	}
	if err := db.Create(&Ledger{MemberID: m1.ID, Delta: -2, Category: "redeem", Reason: "大屏测试兑换", Source: "redeem", OccurredAt: now}).Error; err != nil {
		t.Fatalf("create redeem ledger: %v", err)
	}
	plain := database.User{Username: "bigscreen_plain", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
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
	setupPublicRoutes(r.Group("/api"), db)
	setupAppAdminRoutes(r.Group("/api"), db)
	do := func(path, token string) (int, map[string]interface{}) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		out := map[string]interface{}{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v body=%s", path, err, w.Body.String())
		}
		return w.Code, out
	}

	// 获取大屏链接：有排行榜查看权限的管理员可用；普通账号不可获取。
	if code, out := do("/api/pointshub/admin/bigscreen-link", tok(plain)); code != http.StatusForbidden {
		t.Fatalf("普通账号获取大屏链接应 403，实际 %d: %v", code, out)
	}
	code, out := do("/api/pointshub/admin/bigscreen-link", tok(super))
	if code != http.StatusOK {
		t.Fatalf("超级管理员获取大屏链接应 200，实际 %d: %v", code, out)
	}
	data, _ := out["data"].(map[string]interface{})
	link, _ := data["url"].(string)
	token, _ := data["token"].(string)
	if len(token) != 48 || !strings.HasPrefix(link, "http://example.com/#/bigscreen?token=") || !strings.HasSuffix(link, token) {
		t.Fatalf("大屏链接格式不对: url=%q token=%q", link, token)
	}
	// 再次获取复用同一令牌，已贴到电视上的链接不会失效。
	_, again := do("/api/pointshub/admin/bigscreen-link", tok(super))
	againData, _ := again["data"].(map[string]interface{})
	if againData["token"] != token {
		t.Fatalf("重复获取应复用令牌，得到 %v / %v", againData["token"], token)
	}
	if data["template"] != "classic" || strings.Contains(link, "template=") {
		t.Fatalf("未指定模板时链接不应带 template，并返回默认 classic: %v / %q", data["template"], link)
	}
	// 管理端为大屏链接指定模板：链接带 template 参数，令牌不变；非法模板回落默认。
	code, out = do("/api/pointshub/admin/bigscreen-link?template=wall", tok(super))
	if code != http.StatusOK {
		t.Fatalf("指定模板获取大屏链接应 200，实际 %d: %v", code, out)
	}
	wallData, _ := out["data"].(map[string]interface{})
	wallURL, _ := wallData["url"].(string)
	if wallData["template"] != "wall" || wallData["token"] != token || !strings.HasSuffix(wallURL, "&template=wall") {
		t.Fatalf("指定模板链接不对: %v", wallData)
	}
	code, out = do("/api/pointshub/admin/bigscreen-link?template=not-a-template", tok(super))
	if code != http.StatusOK {
		t.Fatalf("非法模板获取大屏链接应 200 回落默认，实际 %d: %v", code, out)
	}
	badData, _ := out["data"].(map[string]interface{})
	if badData["template"] != "classic" || strings.Contains(badData["url"].(string), "template=") {
		t.Fatalf("非法模板应回落默认且不写入链接: %v", badData)
	}

	// 无令牌 / 错令牌一律拒绝。
	if code, _ := do("/api/pointshub/public/bigscreen", ""); code != http.StatusForbidden {
		t.Fatalf("无令牌访问大屏应 403，实际 %d", code)
	}
	if code, _ := do("/api/pointshub/public/bigscreen?token=deadbeef", ""); code != http.StatusForbidden {
		t.Fatalf("错令牌访问大屏应 403，实际 %d", code)
	}

	// 默认配置：返回所有选中榜单的完整数据、最近动态与站点名，不需要登录。
	code, out = do("/api/pointshub/public/bigscreen?token="+token, "")
	if code != http.StatusOK {
		t.Fatalf("凭令牌读取大屏应 200，实际 %d: %v", code, out)
	}
	payload, _ := out["data"].(map[string]interface{})
	if payload["enabled"] != true || payload["site_name"] != "积分管家" || payload["template"] != "classic" {
		t.Fatalf("大屏基础数据不对: %v", payload)
	}
	// 模板：配置改默认、链接参数覆盖配置、非法参数回落配置。
	if code, out = do("/api/pointshub/public/bigscreen?token="+token+"&template=paper", ""); code != http.StatusOK {
		t.Fatalf("指定模板读取大屏应 200，实际 %d: %v", code, out)
	}
	if p2, _ := out["data"].(map[string]interface{}); p2["template"] != "paper" {
		t.Fatalf("链接 template 参数应覆盖默认模板: %v", p2["template"])
	}
	if code, out = do("/api/pointshub/public/bigscreen?token="+token+"&template=bad", ""); code != http.StatusOK {
		t.Fatalf("非法模板读取大屏应 200 回落默认，实际 %d: %v", code, out)
	}
	if p2, _ := out["data"].(map[string]interface{}); p2["template"] != "classic" {
		t.Fatalf("非法模板参数应回落 classic: %v", p2["template"])
	}
	panels, _ := payload["panels"].([]interface{})
	if len(panels) != 5 {
		t.Fatalf("默认应返回 5 个榜单面板，实际 %d", len(panels))
	}
	first, _ := panels[0].(map[string]interface{})
	rows, _ := first["rows"].([]interface{})
	if first["key"] != "net" || len(rows) == 0 {
		t.Fatalf("默认净得分榜应有数据: %v", first)
	}
	act, _ := payload["activity"].(map[string]interface{})
	if act["enabled"] != true {
		t.Fatalf("默认最近动态应开启: %v", act)
	}
	if _, ok := payload["terms"].(map[string]interface{}); !ok {
		t.Fatalf("大屏应返回术语配置: %v", payload["terms"])
	}

	// 复用排行榜业务配置：只显示两个榜、年度、每榜 1 人、动态只看加分、刷新间隔 45 秒。
	set := func(key, raw string) {
		if err := setBusinessValue(db, key, json.RawMessage(raw)); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	set("leaderboard_metrics", `["balance","net"]`)
	set("leaderboard_period", `"year"`)
	set("leaderboard_top_n", "1")
	set("leaderboard_activity_limit", "2")
	set("leaderboard_activity_types", `["plus"]`)
	set("leaderboard_refresh_seconds", "45")
	set("leaderboard_bigscreen_template", `"gold"`)
	code, out = do("/api/pointshub/public/bigscreen?token="+token, "")
	if code != http.StatusOK {
		t.Fatalf("自定义配置读取大屏应 200，实际 %d: %v", code, out)
	}
	payload, _ = out["data"].(map[string]interface{})
	if payload["period"] != "year" || payload["top_n"].(float64) != 1 || payload["refresh_seconds"].(float64) != 45 || payload["template"] != "gold" {
		t.Fatalf("大屏未应用周期/条数/刷新/模板配置: %v", payload)
	}
	// 链接参数优先于业务配置的默认模板。
	if code, out = do("/api/pointshub/public/bigscreen?token="+token+"&template=aurora", ""); code != http.StatusOK {
		t.Fatalf("链接模板覆盖配置读取大屏应 200，实际 %d: %v", code, out)
	}
	if p2, _ := out["data"].(map[string]interface{}); p2["template"] != "aurora" {
		t.Fatalf("链接模板应优先于业务配置: %v", p2["template"])
	}
	panels, _ = payload["panels"].([]interface{})
	if len(panels) != 2 {
		t.Fatalf("大屏应只显示配置的两个榜，实际 %d", len(panels))
	}
	for _, raw := range panels {
		p := raw.(map[string]interface{})
		if rs, _ := p["rows"].([]interface{}); len(rs) != 1 {
			t.Fatalf("每榜应只取 1 人: %v", p)
		}
	}
	act, _ = payload["activity"].(map[string]interface{})
	actRows, _ := act["rows"].([]interface{})
	if act["limit"].(float64) != 2 || len(actRows) != 1 {
		t.Fatalf("最近动态配置未生效: %v", act)
	}
	if ar := actRows[0].(map[string]interface{}); ar["type"] != "plus" || ar["delta"].(float64) <= 0 {
		t.Fatalf("最近动态应只含加分记录: %v", ar)
	}

	// 排行榜总开关关闭时，大屏返回 enabled=false，由前端给出明确提示。
	set("leaderboard_enabled", "false")
	code, out = do("/api/pointshub/public/bigscreen?token="+token, "")
	if code != http.StatusOK {
		t.Fatalf("关闭排行榜后大屏仍应可访问并返回状态，实际 %d", code)
	}
	payload, _ = out["data"].(map[string]interface{})
	if payload["enabled"] != false {
		t.Fatalf("关闭排行榜后大屏应返回 enabled=false: %v", payload)
	}
}

func TestBigScreenCustomDateRange(t *testing.T) {
	db := newChannelTestDB(t)
	token, err := ensureBigScreenToken(db)
	if err != nil {
		t.Fatalf("ensure token: %v", err)
	}
	var m1 Member
	if err := db.Where("code = ?", "A001").First(&m1).Error; err != nil {
		t.Fatalf("load member: %v", err)
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dOld := today.AddDate(0, 0, -4)
	dIn := today.AddDate(0, 0, -2)
	at := func(d time.Time) time.Time { return d.Add(12 * time.Hour) }
	for _, item := range []struct {
		delta int
		when  time.Time
	}{
		{50, at(dOld)},
		{10, at(dIn)},
		{5, at(today)},
	} {
		if err := db.Create(&Ledger{MemberID: m1.ID, Delta: item.delta, Category: "奖励加分", Reason: "大屏时间段测试", Source: "admin_manual", OccurredAt: item.when}).Error; err != nil {
			t.Fatalf("create ledger: %v", err)
		}
	}
	r := gin.New()
	setupPublicRoutes(r.Group("/api"), db)
	do := func(q string) (int, map[string]interface{}) {
		req := httptest.NewRequest(http.MethodGet, "/api/pointshub/public/bigscreen?"+q, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		out := map[string]interface{}{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v body=%s", err, w.Body.String())
		}
		return w.Code, out
	}
	from := dIn.Format("2006-01-02")
	to := dIn.Format("2006-01-02")
	code, out := do("token=" + token + "&from=" + from + "&to=" + to)
	if code != http.StatusOK {
		t.Fatalf("大屏按时间段读取应 200，实际 %d: %v", code, out)
	}
	payload, _ := out["data"].(map[string]interface{})
	if payload["range_active"] != true || payload["period"] != "custom" || payload["from_date"] != from || payload["to_date"] != to {
		t.Fatalf("大屏时间段元数据不对: %v", payload)
	}
	panels, _ := payload["panels"].([]interface{})
	values := map[string]int{}
	for _, raw := range panels {
		p := raw.(map[string]interface{})
		key, _ := p["key"].(string)
		rows, _ := p["rows"].([]interface{})
		if len(rows) == 0 {
			continue
		}
		first := rows[0].(map[string]interface{})
		if first["name"] == "张三" {
			values[key] = int(first["value"].(float64))
		}
	}
	// 净得分榜只算区间内：老记录 50 与今天 5 都不算；当前积分榜按结束日期截取累计余额：50+10=60。
	if values["net"] != 10 || values["balance"] != 60 || values["plus"] != 10 {
		t.Fatalf("大屏时间段榜单数值不对: %v", values)
	}
	later := dIn.AddDate(0, 0, 1).Format("2006-01-02")
	if code, out := do("token=" + token + "&from=" + later + "&to=" + from); code != http.StatusBadRequest || !strings.Contains(out["message"].(string), "开始日期不能晚于结束日期") {
		t.Fatalf("大屏开始晚于结束应 400: code=%d out=%v", code, out)
	}
	if code, out := do("token=" + token + "&from=bad-date"); code != http.StatusBadRequest || !strings.Contains(out["message"].(string), "开始日期格式不正确") {
		t.Fatalf("大屏非法日期应 400: code=%d out=%v", code, out)
	}
}
