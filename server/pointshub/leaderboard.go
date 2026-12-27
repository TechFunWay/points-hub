package pointshub

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"sort"
	"strings"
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

// leaderboardDateRange 排行榜自定义时间段：from / to 均为本地日期（YYYY-MM-DD，含首尾两天）。
// 不传时沿用业务配置的统计周期；只传 from 表示从该日起至今，只传 to 表示截至该日（含当天）。
type leaderboardDateRange struct {
	active  bool
	hasFrom bool
	hasTo   bool
	from    time.Time
	to      time.Time // 结束日期当天 00:00，用于日期比较
	toExcl  time.Time // 结束日期次日 00:00，用于 occurred_at < toExcl
	fromStr string
	toStr   string
	label   string
}

func leaderboardRangeLabel(r leaderboardDateRange) string {
	switch {
	case r.hasFrom && r.hasTo:
		if r.from.Year() == r.to.Year() {
			return r.fromStr + " 至 " + r.toStr[5:]
		}
		return r.fromStr + " 至 " + r.toStr
	case r.hasFrom:
		return r.fromStr + " 起"
	default:
		return "截至 " + r.toStr
	}
}

// parseLeaderboardDateRange 解析查询串 from / to；格式错误或开始晚于结束返回可直接展示给用户的中文提示。
func parseLeaderboardDateRange(c *gin.Context) (leaderboardDateRange, string) {
	loc := time.Now().Location()
	fromRaw := strings.TrimSpace(c.Query("from"))
	toRaw := strings.TrimSpace(c.Query("to"))
	var r leaderboardDateRange
	if fromRaw != "" {
		d, err := time.ParseInLocation("2006-01-02", fromRaw, loc)
		if err != nil {
			return r, "开始日期格式不正确，请使用 YYYY-MM-DD"
		}
		r.hasFrom = true
		r.from = d
		r.fromStr = d.Format("2006-01-02")
	}
	if toRaw != "" {
		d, err := time.ParseInLocation("2006-01-02", toRaw, loc)
		if err != nil {
			return r, "结束日期格式不正确，请使用 YYYY-MM-DD"
		}
		r.hasTo = true
		r.to = d
		r.toStr = d.Format("2006-01-02")
		r.toExcl = d.AddDate(0, 0, 1)
	}
	if r.hasFrom && r.hasTo && r.from.After(r.to) {
		return r, "开始日期不能晚于结束日期"
	}
	r.active = r.hasFrom || r.hasTo
	if r.active {
		r.label = leaderboardRangeLabel(r)
	}
	return r, ""
}

// leaderboardRows 计算某个榜单的前 N 名。成员停用的不参与排行；并列时按编号升序。
// rng.active 时按所选日期区间统计：净得分/加分/扣分/兑换榜只算区间内流水；
// 当前积分榜是累计余额，按结束日期（含当天）截取快照，未传结束日期时仍为当前全部余额。
func leaderboardRows(db *gorm.DB, metric, period string, excludeRedeem bool, now time.Time, limit int, rng leaderboardDateRange) []leaderboardRow {
	var q *gorm.DB
	switch metric {
	case "balance":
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
	if metric == "balance" {
		if rng.hasTo {
			q = q.Where("occurred_at < ?", rng.toExcl)
		}
	} else if rng.active {
		if rng.hasFrom {
			q = q.Where("occurred_at >= ?", rng.from)
		}
		if rng.hasTo {
			q = q.Where("occurred_at < ?", rng.toExcl)
		}
	} else if start, ok := leaderboardPeriodStart(period, now); ok {
		q = q.Where("occurred_at >= ?", start)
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
type leaderboardSettings struct {
	period         string
	topN           int
	excludeRedeem  bool
	boards         []leaderboardBoardDef
	refreshSeconds int
	activityLimit  int
	activityTypes  []string
}

// loadLeaderboardSettings 读取排行榜业务配置；管理端排行榜与大屏展示共用同一套口径。
func loadLeaderboardSettings(db *gorm.DB) leaderboardSettings {
	period := businessconfig.String(db, "leaderboard_period")
	if period != "month" && period != "year" && period != "all" {
		period = "month"
	}
	topN := clampInt(businessconfig.Int(db, "leaderboard_top_n"), 1, 200)
	return leaderboardSettings{
		period:         period,
		topN:           topN,
		excludeRedeem:  businessconfig.Bool(db, "leaderboard_exclude_redeem"),
		boards:         leaderboardSelectedBoards(db),
		refreshSeconds: clampInt(businessconfig.Int(db, "leaderboard_refresh_seconds"), 0, 600),
		activityLimit:  clampInt(businessconfig.Int(db, "leaderboard_activity_limit"), 0, 200),
		activityTypes:  businessconfig.Strings(db, "leaderboard_activity_types"),
	}
}

func (s leaderboardSettings) activityPayload(db *gorm.DB) gin.H {
	return gin.H{
		"enabled": s.activityLimit > 0 && len(s.activityTypes) > 0,
		"limit":   s.activityLimit,
		"types":   s.activityTypes,
		"rows":    leaderboardActivity(db, s.activityLimit, s.activityTypes),
	}
}

func handleLeaderboard(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !businessconfig.Bool(db, "leaderboard_enabled") {
			response.Success(c, gin.H{"enabled": false})
			return
		}
		now := time.Now()
		cfg := loadLeaderboardSettings(db)
		rng, rangeErr := parseLeaderboardDateRange(c)
		if rangeErr != "" {
			response.ErrorBadRequest(c, rangeErr)
			return
		}
		period, topN, excludeRedeem, boards := cfg.period, cfg.topN, cfg.excludeRedeem, cfg.boards
		periodLabel := leaderboardPeriodLabel(period)
		if rng.active {
			period = "custom"
			periodLabel = rng.label
		}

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
			"period_label":    periodLabel,
			"range_active":    rng.active,
			"from_date":       rng.fromStr,
			"to_date":         rng.toStr,
			"top_n":           topN,
			"exclude_redeem":  excludeRedeem,
			"boards":          boards,
			"refresh_seconds": cfg.refreshSeconds,
			"generated_at":    now.Format("2006-01-02 15:04:05"),
		}
		if valid || len(boards) > 0 {
			desc := ""
			for _, b := range boards {
				if b.Key == boardKey {
					desc = b.Desc
					break
				}
			}
			payload["board"] = gin.H{"key": boardKey, "name": leaderboardBoardName(boardKey), "desc": desc, "rows": leaderboardRows(db, boardKey, period, excludeRedeem, now, topN, rng)}
		}
		payload["activity"] = cfg.activityPayload(db)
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

const bigScreenTokenKey = "leaderboard_bigscreen_token"

// 大屏模板白名单：链接参数与业务配置都只接受这些值，非法值回落到经典模板。
var bigScreenTemplateKeys = []string{"classic", "gold", "aurora", "paper", "wall"}

func validBigScreenTemplate(key string) bool {
	for _, k := range bigScreenTemplateKeys {
		if k == key {
			return true
		}
	}
	return false
}

// bigScreenDefaultTemplate 读取业务配置里的大屏默认模板，未配置或非法时回落 classic。
func bigScreenDefaultTemplate(db *gorm.DB) string {
	t := strings.TrimSpace(businessconfig.String(db, "leaderboard_bigscreen_template"))
	if validBigScreenTemplate(t) {
		return t
	}
	return "classic"
}

// resolveBigScreenTemplate 链接参数优先，其次业务配置；非法参数忽略。
func resolveBigScreenTemplate(db *gorm.DB, query string) string {
	if q := strings.TrimSpace(query); validBigScreenTemplate(q) {
		return q
	}
	return bigScreenDefaultTemplate(db)
}

// ensureBigScreenToken 为大屏展示生成并持久化访问令牌：只在首次获取链接时生成，后续复用，管理员无需每次换链接。
func ensureBigScreenToken(db *gorm.DB) (string, error) {
	if token := strings.TrimSpace(sysGet(db, bigScreenTokenKey, "")); token != "" {
		return token, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := sysSet(db, bigScreenTokenKey, token); err != nil {
		return "", err
	}
	return token, nil
}

// handleBigScreenLink 管理端获取大屏展示链接；链接基址与入口码/个人码同口径（网关下指向应用直连地址）。
func handleBigScreenLink(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := ensureBigScreenToken(db)
		if err != nil {
			response.ErrorInternal(c, "获取大屏链接失败，请稍后重试")
			return
		}
		url := publicBaseURL(c) + "/#/bigscreen?token=" + token
		tpl := resolveBigScreenTemplate(db, c.Query("template"))
		// 只有链接显式指定了合法模板才把 template 写进地址；未指定时不写，打开时仍跟随业务配置的默认模板。
		if q := strings.TrimSpace(c.Query("template")); validBigScreenTemplate(q) {
			url += "&template=" + q
		}
		response.Success(c, gin.H{
			"url":      url,
			"token":    token,
			"template": tpl,
		})
	}
}

// handlePublicBigScreen 大屏只读数据接口：凭令牌访问，无需登录；展示内容全部由排行榜业务配置决定。
func handlePublicBigScreen(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		got := strings.TrimSpace(c.Query("token"))
		want := strings.TrimSpace(sysGet(db, bigScreenTokenKey, ""))
		if got == "" || want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			response.ErrorForbidden(c, "大屏链接无效或已失效，请到管理后台「排行榜 → 大屏展示」重新获取")
			return
		}
		siteName := sysGet(db, sysKeySiteName, "积分管家")
		template := resolveBigScreenTemplate(db, c.Query("template"))
		if !businessconfig.Bool(db, "leaderboard_enabled") {
			response.Success(c, gin.H{
				"enabled":   false,
				"site_name": siteName,
				"terms":     businessconfig.JSON(db, "terms"),
			})
			return
		}
		now := time.Now()
		cfg := loadLeaderboardSettings(db)
		rng, rangeErr := parseLeaderboardDateRange(c)
		if rangeErr != "" {
			response.ErrorBadRequest(c, rangeErr)
			return
		}
		period := cfg.period
		periodLabel := leaderboardPeriodLabel(cfg.period)
		if rng.active {
			period = "custom"
			periodLabel = rng.label
		}
		panels := make([]gin.H, 0, len(cfg.boards))
		for _, b := range cfg.boards {
			panels = append(panels, gin.H{
				"key":  b.Key,
				"name": b.Name,
				"desc": b.Desc,
				"rows": leaderboardRows(db, b.Key, period, cfg.excludeRedeem, now, cfg.topN, rng),
			})
		}
		response.Success(c, gin.H{
			"enabled":         true,
			"site_name":       siteName,
			"terms":           businessconfig.JSON(db, "terms"),
			"period":          period,
			"period_label":    periodLabel,
			"range_active":    rng.active,
			"from_date":       rng.fromStr,
			"to_date":         rng.toStr,
			"top_n":           cfg.topN,
			"exclude_redeem":  cfg.excludeRedeem,
			"boards":          cfg.boards,
			"panels":          panels,
			"activity":        cfg.activityPayload(db),
			"refresh_seconds": cfg.refreshSeconds,
			"template":        template,
			"generated_at":    now.Format("2006-01-02 15:04:05"),
		})
	}
}
