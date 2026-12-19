package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type lbTestResp struct {
	Data struct {
		Enabled       bool   `json:"enabled"`
		Period        string `json:"period"`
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
