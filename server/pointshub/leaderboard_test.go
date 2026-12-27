package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type lbTestResp struct {
	Data struct {
		Enabled       bool   `json:"enabled"`
		Period        string `json:"period"`
		PeriodLabel   string `json:"period_label"`
		RangeActive   bool   `json:"range_active"`
		FromDate      string `json:"from_date"`
		ToDate        string `json:"to_date"`
		TopN          int    `json:"top_n"`
		ExcludeRedeem bool   `json:"exclude_redeem"`
		Boards        []struct {
			Key string `json:"key"`
		} `json:"boards"`
		Board struct {
			Key  string `json:"key"`
			Rows []struct {
				Rank     int    `json:"rank"`
				MemberID uint   `json:"member_id"`
				Name     string `json:"name"`
				Value    int    `json:"value"`
			} `json:"rows"`
		} `json:"board"`
		Activity struct {
			Enabled bool `json:"enabled"`
			Limit   int  `json:"limit"`
			Rows    []struct {
				Delta int    `json:"delta"`
				Type  string `json:"type"`
			} `json:"rows"`
		} `json:"activity"`
		RefreshSeconds int `json:"refresh_seconds"`
	} `json:"data"`
}

func TestLeaderboardMetricsAndConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newChannelTestDB(t)

	var m1 Member
	if err := db.Where("code = ?", "A001").First(&m1).Error; err != nil {
		t.Fatal(err)
	}
	m2 := Member{Code: "B002", Name: "李四", GroupName: "二车间", Status: "active", Credential: "777777", PersonalToken: "PTTESTTOKEN000000000000000000ZZ"}
	if err := db.Create(&m2).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := time.Date(now.Year(), 1, 15, 10, 0, 0, 0, now.Location())
	add := func(mid uint, delta int, cat, reason string, at time.Time) {
		if err := db.Create(&Ledger{MemberID: mid, Delta: delta, Category: cat, Reason: reason, Source: "admin_manual", OccurredAt: at}).Error; err != nil {
			t.Fatal(err)
		}
	}
	add(m1.ID, 10, "奖励加分", "本月加分", now)
	add(m1.ID, -3, "处罚扣分", "本月扣分", now)
	add(m1.ID, -2, "redeem", "本月兑换", now)
	add(m1.ID, 50, "奖励加分", "去年加分", old)
	add(m2.ID, 8, "奖励加分", "本月加分", now)
	add(m2.ID, -1, "处罚扣分", "本月扣分", now.AddDate(-1, 0, 0))

	router := gin.New()
	router.GET("/leaderboard", handleLeaderboard(db))
	get := func(q string) lbTestResp {
		req := httptest.NewRequest(http.MethodGet, "/leaderboard"+q, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var out lbTestResp
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v body=%s", err, w.Body.String())
		}
		return out
	}

	d := get("")
	if !d.Data.Enabled || d.Data.Period != "month" || d.Data.TopN != 30 || len(d.Data.Boards) != 5 {
		t.Fatalf("unexpected defaults: %+v", d.Data)
	}
	if d.Data.Board.Key != "net" || len(d.Data.Board.Rows) != 2 {
		t.Fatalf("default board should be net with 2 rows: %+v", d.Data.Board)
	}
	if d.Data.Board.Rows[0].Name != "李四" || d.Data.Board.Rows[0].Value != 8 || d.Data.Board.Rows[1].Value != 7 {
		t.Fatalf("net should exclude redeem: %+v", d.Data.Board.Rows)
	}

	bal := get("?board=balance")
	if bal.Data.Board.Key != "balance" || bal.Data.Board.Rows[0].Name != "张三" || bal.Data.Board.Rows[0].Value != 55 {
		t.Fatalf("balance all-time wrong: %+v", bal.Data.Board.Rows)
	}
	if get("?board=plus").Data.Board.Rows[0].Value != 10 {
		t.Fatalf("plus month wrong")
	}
	if get("?board=minus").Data.Board.Rows[0].Value != 3 {
		t.Fatalf("minus month wrong")
	}
	if get("?board=redeem").Data.Board.Rows[0].Value != 2 {
		t.Fatalf("redeem month wrong")
	}

	// 配置驱动的口径：年度、含兑换、top_n=1、只展示两个榜。
	set := func(key, raw string) {
		if err := setBusinessValue(db, key, json.RawMessage(raw)); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	set("leaderboard_period", `"year"`)
	set("leaderboard_exclude_redeem", "false")
	set("leaderboard_top_n", "1")
	set("leaderboard_metrics", `["balance","net"]`)
	y := get("?board=net")
	if y.Data.Period != "year" || y.Data.TopN != 1 || len(y.Data.Board.Rows) != 1 {
		t.Fatalf("config not applied (period/topN): %+v", y.Data)
	}
	if y.Data.Board.Rows[0].Value != 55 {
		t.Fatalf("year net including redeem = %+v, want 55", y.Data.Board.Rows)
	}
	if len(y.Data.Boards) != 2 {
		t.Fatalf("metrics selection not applied: %+v", y.Data.Boards)
	}

	set("leaderboard_activity_limit", "5")
	set("leaderboard_activity_types", `["plus"]`)
	a := get("?board=balance").Data.Activity
	if a.Limit != 5 || !a.Enabled || len(a.Rows) == 0 {
		t.Fatalf("activity config not applied: %+v", a)
	}
	for _, r := range a.Rows {
		if r.Type != "plus" || r.Delta <= 0 {
			t.Fatalf("activity filter should be plus only: %+v", a.Rows)
		}
	}

	set("leaderboard_enabled", "false")
	if get("").Data.Enabled {
		t.Fatal("disabled leaderboard still returns enabled")
	}
}

func TestLeaderboardCustomDateRange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newChannelTestDB(t)
	var m1 Member
	if err := db.Where("code = ?", "A001").First(&m1).Error; err != nil {
		t.Fatal(err)
	}
	m2 := Member{Code: "B002", Name: "李四", GroupName: "二车间", Status: "active", Credential: "777777", PersonalToken: "PTTESTTOKEN000000000000000000YY"}
	if err := db.Create(&m2).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	d1 := today.AddDate(0, 0, -4)
	d2 := today.AddDate(0, 0, -3)
	d3 := today.AddDate(0, 0, -2)
	d4 := today
	at := func(d time.Time) time.Time { return d.Add(12 * time.Hour) }
	add := func(mid uint, delta int, cat, reason string, when time.Time) {
		if err := db.Create(&Ledger{MemberID: mid, Delta: delta, Category: cat, Reason: reason, Source: "admin_manual", OccurredAt: when}).Error; err != nil {
			t.Fatal(err)
		}
	}
	add(m1.ID, 50, "奖励加分", "区间外加分", at(d1))
	add(m1.ID, 10, "奖励加分", "区间内加分", at(d2))
	add(m1.ID, -3, "处罚扣分", "区间内扣分", at(d3))
	add(m1.ID, 20, "奖励加分", "区间后加分", at(d4))
	add(m2.ID, 8, "奖励加分", "区间内加分", at(d2))

	from := d2.Format("2006-01-02")
	to := d3.Format("2006-01-02")
	router := gin.New()
	router.GET("/leaderboard", handleLeaderboard(db))
	getRaw := func(q string) (int, []byte) {
		req := httptest.NewRequest(http.MethodGet, "/leaderboard"+q, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	get := func(q string) lbTestResp {
		code, body := getRaw(q)
		if code != http.StatusOK {
			t.Fatalf("query %s status=%d body=%s", q, code, body)
		}
		var out lbTestResp
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("decode: %v body=%s", err, body)
		}
		return out
	}
	rangeQ := "from=" + from + "&to=" + to

	net := get("?board=net&" + rangeQ)
	if !net.Data.RangeActive || net.Data.Period != "custom" || net.Data.FromDate != from || net.Data.ToDate != to {
		t.Fatalf("range meta wrong: %+v", net.Data)
	}
	if net.Data.PeriodLabel == "" || net.Data.Board.Rows[0].Name != "李四" || net.Data.Board.Rows[0].Value != 8 || net.Data.Board.Rows[1].Value != 7 {
		t.Fatalf("net range wrong: %+v", net.Data.Board.Rows)
	}
	if plus := get("?board=plus&" + rangeQ); plus.Data.Board.Rows[0].Name != "张三" || plus.Data.Board.Rows[0].Value != 10 || plus.Data.Board.Rows[1].Value != 8 {
		t.Fatalf("plus range wrong: %+v", plus.Data.Board.Rows)
	}
	if minus := get("?board=minus&" + rangeQ); len(minus.Data.Board.Rows) != 1 || minus.Data.Board.Rows[0].Value != 3 {
		t.Fatalf("minus range wrong: %+v", minus.Data.Board.Rows)
	}
	// 当前积分榜按结束日期（含当天）截取累计余额：区间前 50 + 区间内 10 - 3 = 57，不含区间后的 20。
	if bal := get("?board=balance&" + rangeQ); bal.Data.Board.Rows[0].Value != 57 {
		t.Fatalf("balance snapshot at end date wrong: %+v", bal.Data.Board.Rows)
	}
	// 只传开始日期：当前积分榜仍为当前全部余额 77，净得分榜只算开始日期起至今。
	onlyFrom := get("?board=balance&from=" + from)
	if !onlyFrom.Data.RangeActive || onlyFrom.Data.ToDate != "" || onlyFrom.Data.Board.Rows[0].Value != 77 {
		t.Fatalf("balance from-only should remain current total: %+v", onlyFrom.Data)
	}
	if nf := get("?board=net&from=" + from); nf.Data.Board.Rows[0].Name != "张三" || nf.Data.Board.Rows[0].Value != 27 {
		t.Fatalf("net from-only wrong: %+v", nf.Data.Board.Rows)
	}
	// 只传结束日期：净得分榜截至结束日（含当天），当前积分榜为截至结束日的余额。
	if ot := get("?board=net&to=" + to); ot.Data.Board.Rows[0].Name != "张三" || ot.Data.Board.Rows[0].Value != 57 || ot.Data.Board.Rows[1].Value != 8 {
		t.Fatalf("net to-only wrong: %+v", ot.Data.Board.Rows)
	}
	if otb := get("?board=balance&to=" + to); otb.Data.Board.Rows[0].Value != 57 {
		t.Fatalf("balance to-only wrong: %+v", otb.Data.Board.Rows)
	}
	// 日期格式错误与开始晚于结束都返回 400 + 可读中文提示，而不是静默回退。
	if code, body := getRaw("?from=2026-13-40"); code != http.StatusBadRequest || !strings.Contains(string(body), "开始日期格式不正确") {
		t.Fatalf("bad from should 400: code=%d body=%s", code, body)
	}
	if code, body := getRaw("?to=not-a-date"); code != http.StatusBadRequest || !strings.Contains(string(body), "结束日期格式不正确") {
		t.Fatalf("bad to should 400: code=%d body=%s", code, body)
	}
	if code, body := getRaw("?from=" + to + "&to=" + from); code != http.StatusBadRequest || !strings.Contains(string(body), "开始日期不能晚于结束日期") {
		t.Fatalf("reversed range should 400: code=%d body=%s", code, body)
	}
}
