package pointshub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
)

func TestDeleteRewardTransactsAndAuditsWithoutPanic(t *testing.T) {
	db := newConfigTestDB(t)

	stock := 5
	rw := Reward{Name: "回归删除礼品", Kind: "physical", Cost: 8, Stock: &stock, Active: true}
	if err := db.Create(&rw).Error; err != nil {
		t.Fatalf("seed reward: %v", err)
	}
	logs := []RewardStockLog{
		{RewardID: rw.ID, RewardName: rw.Name, Delta: 5, Balance: 5, Kind: "init", Note: "初始库存", OccurredAt: time.Now()},
		{RewardID: rw.ID, RewardName: rw.Name, Delta: -1, Balance: 4, Kind: "out", Note: "手工出库", OccurredAt: time.Now()},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatalf("seed stock logs: %v", err)
	}
	rejected := Redemption{
		MemberID: 1, MemberName: "张三", MemberCode: "T001", RewardID: rw.ID, RewardName: rw.Name,
		CostSnapshot: rw.Cost, Quantity: 1, TotalCost: rw.Cost, Status: "rejected",
	}
	if err := db.Create(&rejected).Error; err != nil {
		t.Fatalf("seed rejected redemption: %v", err)
	}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("userID", uint(1))
		c.Set("username", "tester")
		c.Next()
	})
	router.DELETE("/rewards/:id", handleDeleteReward(db))
	doDelete := func(id uint) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/rewards/"+itoa(int(id)), nil)
		router.ServeHTTP(w, req)
		return w
	}

	// 存在已驳回兑换记录时可以删除；事务提交后不得 panic，且要写审计。
	w := doDelete(rw.ID)
	_, _, msg := undoResp(t, w)
	if w.Code != http.StatusOK || msg != "success" {
		t.Fatalf("删除礼品失败: status=%d msg=%q body=%s", w.Code, msg, w.Body.String())
	}
	var gone Reward
	if err := db.Unscoped().First(&gone, rw.ID).Error; err == nil {
		t.Fatalf("礼品应已删除: %+v", gone)
	}
	var stockLogCnt int64
	db.Model(&RewardStockLog{}).Where("reward_id = ?", rw.ID).Count(&stockLogCnt)
	if stockLogCnt != 0 {
		t.Fatalf("礼品库存流水应随礼品清理，剩余 %d 条", stockLogCnt)
	}
	var auditCnt int64
	db.Model(&database.AuditLog{}).Where("action = ? AND target_id = ?", "pointshub_reward_delete", rw.ID).Count(&auditCnt)
	if auditCnt != 1 {
		t.Fatalf("删除礼品审计记录 = %d, want 1", auditCnt)
	}

	// 存在待审核兑换时拒绝删除，礼品尝存、库存流水与审计都不变。
	stock2 := 3
	pendingReward := Reward{Name: "待审核占用礼品", Kind: "physical", Cost: 6, Stock: &stock2, Active: true}
	if err := db.Create(&pendingReward).Error; err != nil {
		t.Fatalf("seed second reward: %v", err)
	}
	if err := db.Create(&RewardStockLog{RewardID: pendingReward.ID, RewardName: pendingReward.Name, Delta: 3, Balance: 3, Kind: "init", OccurredAt: time.Now()}).Error; err != nil {
		t.Fatalf("seed second stock log: %v", err)
	}
	pending := Redemption{
		MemberID: 1, MemberName: "张三", MemberCode: "T001", RewardID: pendingReward.ID, RewardName: pendingReward.Name,
		CostSnapshot: pendingReward.Cost, Quantity: 1, TotalCost: pendingReward.Cost, Status: "pending",
	}
	if err := db.Create(&pending).Error; err != nil {
		t.Fatalf("seed pending redemption: %v", err)
	}

	w = doDelete(pendingReward.ID)
	_, _, msg = undoResp(t, w)
	if w.Code != http.StatusBadRequest || !strings.Contains(msg, "兑换记录") || !strings.Contains(msg, "下架") {
		t.Fatalf("待审核兑换应拦截删除: status=%d msg=%q", w.Code, msg)
	}
	var kept Reward
	if err := db.First(&kept, pendingReward.ID).Error; err != nil {
		t.Fatalf("拦截后礼品不应被删除: %v", err)
	}
	var keptLogs int64
	db.Model(&RewardStockLog{}).Where("reward_id = ?", pendingReward.ID).Count(&keptLogs)
	if keptLogs != 1 {
		t.Fatalf("拦截后库存流水应保留，实际 %d 条", keptLogs)
	}
	db.Model(&database.AuditLog{}).Where("action = ? AND target_id = ?", "pointshub_reward_delete", pendingReward.ID).Count(&auditCnt)
	if auditCnt != 0 {
		t.Fatalf("拦截删除不应写删除审计，实际 %d 条", auditCnt)
	}
}