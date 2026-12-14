package pointshub

import (
	"time"

	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handleOverview 管理端数据概览：只做统计，不返回明细。
// 近 7 天趋势在 Go 里按本地日期分桶，避免依赖各库不同的日期函数（换库不改代码）。
func handleOverview(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var members, activeMembers int64
		db.Model(&Member{}).Count(&members)
		db.Model(&Member{}).Where("status = ?", "active").Count(&activeMembers)

		var pending, activeRewards int64
		db.Model(&Redemption{}).Where("status = ?", "pending").Count(&pending)
		db.Model(&Reward{}).Where("active = ?", true).Count(&activeRewards)

		now := time.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		start := today.AddDate(0, 0, -6)
		var recent []Ledger
		db.Model(&Ledger{}).Select("delta", "occurred_at").Where("occurred_at >= ?", start).Find(&recent)
		dayKey := func(t time.Time) string {
			return t.Format("2006-01-02")
		}
		buckets := map[string]struct{ plus, minus, count int }{}
		for i := range recent {
			k := dayKey(recent[i].OccurredAt.In(now.Location()))
			b := buckets[k]
			if recent[i].Delta > 0 {
				b.plus += recent[i].Delta
			} else {
				b.minus -= recent[i].Delta
			}
			b.count++
			buckets[k] = b
		}
		trend := make([]gin.H, 0, 7)
		todayPlus, todayMinus, todayCount := 0, 0, 0
		for i := 0; i < 7; i++ {
			d := start.AddDate(0, 0, i)
			b := buckets[dayKey(d)]
			label := itoa(int(d.Month())) + "/" + itoa(d.Day())
			trend = append(trend, gin.H{"label": label, "plus": b.plus, "minus": b.minus})
			if i == 6 {
				todayPlus, todayMinus, todayCount = b.plus, b.minus, b.count
			}
		}

		var reward, penalty, redeem int
		db.Model(&Ledger{}).Where("delta > 0").Select("COALESCE(SUM(delta),0)").Row().Scan(&reward)
		db.Model(&Ledger{}).Where("delta < 0 AND category <> ?", "redeem").Select("COALESCE(SUM(-delta),0)").Row().Scan(&penalty)
		db.Model(&Ledger{}).Where("category = ?", "redeem").Select("COALESCE(SUM(-delta),0)").Row().Scan(&redeem)

		// 每个成员的当前余额一次聚合出来，再按分组汇总，避免 N+1。
		type sumRow struct {
			MemberID uint
			Total    int
		}
		var sums []sumRow
		db.Model(&Ledger{}).Select("member_id, COALESCE(SUM(delta),0) AS total").Group("member_id").Scan(&sums)
		balanceOfMember := make(map[uint]int, len(sums))
		for _, s := range sums {
			balanceOfMember[s.MemberID] = s.Total
		}
		var allMembers []Member
		db.Select("id", "group_name", "status").Find(&allMembers)
		type groupAgg struct {
			name    string
			members int
			balance int
		}
		groupMap := map[string]*groupAgg{}
		order := []string{}
		totalBalance, activeCount := 0, 0
		for i := range allMembers {
			name := allMembers[i].GroupName
			if name == "" {
				name = "未分组"
			}
			g, ok := groupMap[name]
			if !ok {
				g = &groupAgg{name: name}
				groupMap[name] = g
				order = append(order, name)
			}
			g.members++
			g.balance += balanceOfMember[allMembers[i].ID]
			if allMembers[i].Status == "active" {
				totalBalance += balanceOfMember[allMembers[i].ID]
				activeCount++
			}
		}
		groups := make([]gin.H, 0, len(order))
		for _, name := range order {
			g := groupMap[name]
			groups = append(groups, gin.H{"name": g.name, "members": g.members, "balance": g.balance})
		}
		// 按余额降序（简单插入排序，分组数量小）。
		for i := 1; i < len(groups); i++ {
			for j := i; j > 0 && groups[j]["balance"].(int) > groups[j-1]["balance"].(int); j-- {
				groups[j], groups[j-1] = groups[j-1], groups[j]
			}
		}

		type statusRow struct {
			Status string
			Total  int
		}
		var stats []statusRow
		db.Model(&Redemption{}).Select("status, COUNT(*) AS total").Group("status").Scan(&stats)
		redeemStats := gin.H{"pending": 0, "approved": 0, "rejected": 0}
		for _, s := range stats {
			redeemStats[s.Status] = s.Total
		}

		avg := 0
		if activeCount > 0 {
			avg = totalBalance / activeCount
		}
		response.Success(c, gin.H{
			"members":        members,
			"active_members": activeMembers,
			"pending":        pending,
			"rewards":        activeRewards,
			"today_plus":     todayPlus,
			"today_minus":    todayMinus,
			"today_count":    todayCount,
			"trend":          trend,
			"mix":            gin.H{"reward": reward, "penalty": penalty, "redeem": redeem},
			"groups":         groups,
			"redeem_stats":   redeemStats,
			"avg_balance":    avg,
		})
	}
}
