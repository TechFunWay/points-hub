package pointshub

import (
	"sort"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 排行榜：管理端「全员积分排行榜」页面。所有维度都由业务配置里的「排行榜」分组决定：
//   - leaderboard_metrics  显示哪些榜单
//   - leaderboard_period   月度 / 年度 / 全部
//   - leaderboard_top_n    每榜取前 N 名
//   - leaderboard_exclude_redeem 净得分 / 加分 / 扣分榜是否排除兑换流水
//   - leaderboard_activity_limit / types  右侧最近动态的条数与类型
//   - leaderboard_refresh_seconds  页面自动刷新间隔
// 榜单口径与 overview 一致：兑换流水都落在 category=redeem 的分类下。

type leaderboardBoardDef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

var leaderboardBoardDefs = []leaderboardBoardDef{
	{Key: "net", Name: "净得分榜", Desc: "加分减扣分后的净得分（可配置是否含兑换）"},
	{Key: "balance", Name: "当前积分榜", Desc: "当前累计可用积分"},
	{Key: "plus", Name: "加分榜", Desc: "周期内加分合计"},
	{Key: "minus", Name: "扣分榜", Desc: "周期内扣分合计"},
	{Key: "redeem", Name: "兑换榜", Desc: "周期内兑换消耗的积分"},
}

func leaderboardBoardName(key string) string {
	for _, d := range leaderboardBoardDefs {
		if d.Key == key {
			return d.Name
		}
	}
	return key
}

func leaderboardPeriodLabel(period string) string {
	switch period {
	case "year":
		return "本年"
	case "all":
		return "全部"
	default:
		return "本月"
	}
}

// leaderboardSelectedBoards 按配置的勾选顺序（再按固定展示顺序）返回要显示的榜单。
func leaderboardSelectedBoards(db *gorm.DB) []leaderboardBoardDef {
	sel := map[string]bool{}
	for _, k := range businessconfig.Strings(db, "leaderboard_metrics") {
		sel[k] = true
	}
	out := make([]leaderboardBoardDef, 0, len(leaderboardBoardDefs))
	for _, d := range leaderboardBoardDefs {
		if sel[d.Key] {
			out = append(out, d)
		}
	}
	return out
}

// leaderboardPeriodStart 返回周期起点；period=all 时第二个返回值为 false。
func leaderboardPeriodStart(period string, now time.Time) (time.Time, bool) {
	switch period {
	case "year":
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location()), true
	case "all":
		return time.Time{}, false
	default:
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()), true
	}
}

type leaderboardAgg struct {
	MemberID uint
	Value    int
}

type leaderboardRow struct {
	Rank      int    `json:"rank"`
	MemberID  uint   `json:"member_id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	GroupName string `json:"group_name"`
	Value     int    `json:"value"`
}

// leaderboardRows 计算某个榜单的前 N 名。成员停用的不参与排行；并列时按编号升序。
func leaderboardRows(db *gorm.DB, metric, period string, excludeRedeem bool, now time.Time, limit int) []leaderboardRow {
	var q *gorm.DB
	switch metric {
	case "balance":
		// 当前积分 = 全部流水之和，不受周期影响。
		q = db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(delta),0) AS value")
	case "net":
		q = db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(delta),0) AS value")
		if excludeRedeem {
			q = q.Where("category <> ?", "redeem")
		}
	case "plus":
		q = db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(delta),0) AS value").Where("delta > 0")
		if excludeRedeem {
			q = q.Where("category <> ?", "redeem")
		}
	case "minus":
		q = db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(-delta),0) AS value").Where("delta < 0")
		if excludeRedeem {
			q = q.Where("category <> ?", "redeem")
		}
	case "redeem":
		q = db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(-delta),0) AS value").Where("delta < 0 AND category = ?", "redeem")
	default:
		return []leaderboardRow{}
	}
	if metric != "balance" {
		if start, ok := leaderboardPeriodStart(period, now); ok {
			q = q.Where("occurred_at >= ?", start)
		}
	}
	q = q.Group("member_id")
	var aggs []leaderboardAgg
	if err := q.Scan(&aggs).Error; err != nil {
		return []leaderboardRow{}
	}

	var members []Member
	db.Select("id", "name", "code", "group_name", "status").Find(&members)
	byID := make(map[uint]*Member, len(members))
	for i := range members {
		byID[members[i].ID] = &members[i]
	}
	rows := make([]leaderboardRow, 0, len(aggs))
	for _, a := range aggs {
		m := byID[a.MemberID]
		if m == nil || m.Status != "active" {
			continue
		}
		// 加分 / 扣分 / 兑换榜只列有实际发生的人；净得分允许负值但跳过 0。
		if metric == "plus" || metric == "minus" || metric == "redeem" {
			if a.Value <= 0 {
				continue
			}
		}
		if metric == "net" && a.Value == 0 {
			continue
		}
		rows = append(rows, leaderboardRow{MemberID: m.ID, Name: m.Name, Code: m.Code, GroupName: m.GroupName, Value: a.Value})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Value != rows[j].Value {
			return rows[i].Value > rows[j].Value
		}
		return rows[i].Code < rows[j].Code
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows
}

// leaderboardActivity 返回最近动态：按配置的类型筛选，occurred_at 倒序。
func leaderboardActivity(db *gorm.DB, limit int, types []string) []gin.H {
	out := make([]gin.H, 0)
	if limit <= 0 || len(types) == 0 {
		return out
	}
	want := map[string]bool{}
	for _, t := range types {
		if t == "plus" || t == "minus" || t == "redeem" {
			want[t] = true
		}
	}
	if len(want) == 0 {
		return out
	}
	var conds []string
	var args []interface{}
	if want["plus"] {
		conds = append(conds, "(category <> ? AND delta > 0)")
		args = append(args, "redeem")
	}
	if want["minus"] {
		conds = append(conds, "(category <> ? AND delta < 0)")
		args = append(args, "redeem")
	}
	if want["redeem"] {
		conds = append(conds, "category = ?")
		args = append(args, "redeem")
	}
	q := db.Model(&Ledger{}).Where("("+joinStrings(conds, " OR ")+")", args...)
	var rows []Ledger
	if err := q.Order("occurred_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return out
	}
	ids := make([]uint, 0, len(rows))
	seen := map[uint]bool{}
	for _, r := range rows {
		if !seen[r.MemberID] {
			seen[r.MemberID] = true
			ids = append(ids, r.MemberID)
		}
	}
	type memberLite struct {
		ID   uint
		Name string
		Code string
	}
	var ms []memberLite
	if len(ids) > 0 {
		db.Model(&Member{}).Select("id", "name", "code").Where("id IN ?", ids).Find(&ms)
	}
	mname := make(map[uint]memberLite, len(ms))
	for _, m := range ms {
		mname[m.ID] = m
	}
	for _, r := range rows {
		typ := "plus"
		if r.Category == "redeem" {
			typ = "redeem"
		} else if r.Delta < 0 {
			typ = "minus"
		}
		m := mname[r.MemberID]
		out = append(out, gin.H{
			"id": r.ID, "member_id": r.MemberID, "member_name": m.Name, "member_code": m.Code,
			"delta": r.Delta, "category": r.Category, "reason": r.Reason, "source": r.Source,
			"operator_name": r.OperatorName, "occurred_at": r.OccurredAt, "type": typ,
		})
	}
	return out
}

func joinStrings(ss []string, sep string) string {
	if len(ss) == 0 {
		return ""
	}
	out := ss[0]
	for _, s := range ss[1:] {
		out += sep + s
	}
	return out
}

// handleLeaderboard 管理端积分排行榜数据：榜单配置 + 当前榜单 + 最近动态。
// 读取权限沿用 member.view（看榜与看成员流水同一类只读权限）。
func handleLeaderboard(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !businessconfig.Bool(db, "leaderboard_enabled") {
			response.Success(c, gin.H{"enabled": false})
			return
		}
		now := time.Now()
		period := businessconfig.String(db, "leaderboard_period")
		if period != "month" && period != "year" && period != "all" {
			period = "month"
		}
		topN := businessconfig.Int(db, "leaderboard_top_n")
		if topN < 1 {
			topN = 1
		}
		if topN > 200 {
			topN = 200
		}
		excludeRedeem := businessconfig.Bool(db, "leaderboard_exclude_redeem")
		boards := leaderboardSelectedBoards(db)

		boardKey := c.Query("board")
		valid := false
		for _, b := range boards {
			if b.Key == boardKey {
				valid = true
				break
			}
		}
		if !valid && len(boards) > 0 {
			boardKey = boards[0].Key
		}
		payload := gin.H{
			"enabled":         true,
			"period":          period,
			"period_label":    leaderboardPeriodLabel(period),
			"top_n":           topN,
			"exclude_redeem":  excludeRedeem,
			"boards":          boards,
			"refresh_seconds": clampInt(businessconfig.Int(db, "leaderboard_refresh_seconds"), 0, 600),
			"generated_at":    now.Format("2006-01-02 15:04:05"),
		}
		if valid || len(boards) > 0 {
			payload["board"] = gin.H{"key": boardKey, "name": leaderboardBoardName(boardKey), "rows": leaderboardRows(db, boardKey, period, excludeRedeem, now, topN)}
		}
		actLimit := clampInt(businessconfig.Int(db, "leaderboard_activity_limit"), 0, 200)
		actTypes := businessconfig.Strings(db, "leaderboard_activity_types")
		payload["activity"] = gin.H{
			"enabled": actLimit > 0 && len(actTypes) > 0,
			"limit":   actLimit,
			"types":   actTypes,
			"rows":    leaderboardActivity(db, actLimit, actTypes),
		}
		response.Success(c, payload)
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
