package pointshub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestDeleteMemberBlocksPendingAndCleansLedger(t *testing.T) {
	db := newConfigTestDB(t)

	m := Member{Code: "D001", Account: "delme", Name: "待删除成员", GroupName: "测试组", Status: "active", Credential: "123456", PersonalToken: "PTDELETEMEMBER000000000000000001"}
	other := Member{Code: "D002", Name: "保留成员", GroupName: "测试组", Status: "active", Credential: "654321", PersonalToken: "PTDELETEMEMBER000000000000000002"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("seed other member: %v", err)
	}
	now := time.Now()
	ledgers := []Ledger{
		{MemberID: m.ID, Delta: 12, Category: "奖励加分", Reason: "保留测试流水", Source: "admin_manual", OccurredAt: now},
		{MemberID: other.ID, Delta: 7, Category: "奖励加分", Reason: "其他成员流水", Source: "admin_manual", OccurredAt: now},
	}
	if err := db.Create(&ledgers).Error; err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	rw := Reward{Name: "测试礼品", Kind: "physical", Cost: 5, Active: true}
	if err := db.Create(&rw).Error; err != nil {
		t.Fatalf("seed reward: %v", err)
	}
	pending := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, RewardID: rw.ID, RewardName: rw.Name, CostSnapshot: rw.Cost, Quantity: 1, TotalCost: rw.Cost, Status: "pending"}
	if err := db.Create(&pending).Error; err != nil {
		t.Fatalf("seed pending redemption: %v", err)
	}
	pref := UserPref{Scope: "member", PrincipalID: m.ID, BrandColor: "blue"}
	if err := db.Create(&pref).Error; err != nil {
		t.Fatalf("seed member pref: %v", err)
	}

	router := gin.New()
	router.DELETE("/members/:id", handleDeleteMember(db))
	doDelete := func(id uint) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/members/"+itoa(int(id)), nil)
		router.ServeHTTP(w, req)
		return w
	}

	// 有待审核兑换申请时拦截，成员与流水都不能动。
	w := doDelete(m.ID)
	_, _, msg := undoResp(t, w)
	if w.Code != http.StatusBadRequest || !strings.Contains(msg, "待审核") || !strings.Contains(msg, "兑换审核") {
		t.Fatalf("待审核兑换申请应拦截删除: status=%d msg=%q", w.Code, msg)
	}
	var still Member
	if err := db.First(&still, m.ID).Error; err != nil {
		t.Fatalf("拦截后成员不应被删除: %v", err)
	}
	if got := balanceOf(db, m.ID); got != 12 {
		t.Fatalf("拦截后余额 = %d, want 12", got)
	}

	// 处理完待审核兑换后可以删除：成员记录硬删除、成员偏好删除、积分流水软删除。
	if err := db.Model(&Redemption{}).Where("id = ?", pending.ID).Update("status", "rejected").Error; err != nil {
		t.Fatalf("resolve pending: %v", err)
	}
	w = doDelete(m.ID)
	if _, _, msg := undoResp(t, w); w.Code != http.StatusOK || msg != "success" {
		t.Fatalf("删除成员失败: status=%d msg=%q body=%s", w.Code, msg, w.Body.String())
	}
	var gone Member
	if err := db.Unscoped().First(&gone, m.ID).Error; err == nil {
		t.Fatalf("成员应已彻底删除: %+v", gone)
	}
	if got := balanceOf(db, m.ID); got != 0 {
		t.Fatalf("删除后余额 = %d, want 0", got)
	}
	var activeLedgers, allLedgers int64
	db.Model(&Ledger{}).Where("member_id = ?", m.ID).Count(&activeLedgers)
	db.Unscoped().Model(&Ledger{}).Where("member_id = ? AND deleted_at IS NOT NULL", m.ID).Count(&allLedgers)
	if activeLedgers != 0 || allLedgers != 1 {
		t.Fatalf("成员流水应软删除留档: active=%d archived=%d", activeLedgers, allLedgers)
	}
	if got := balanceOf(db, other.ID); got != 7 {
		t.Fatalf("其他成员余额受影响: got %d, want 7", got)
	}
	var prefCount int64
	db.Model(&UserPref{}).Where("scope = ? AND principal_id = ?", "member", m.ID).Count(&prefCount)
	if prefCount != 0 {
		t.Fatalf("成员偏好未清理: %d", prefCount)
	}
	var kept Redemption
	if err := db.First(&kept, pending.ID).Error; err != nil {
		t.Fatalf("历史兑换记录应保留: %v", err)
	}

	// 编号与账号释放后可重新建档；重复删除返回不存在。
	again := Member{Code: "D001", Account: "delme", Name: "重新建档", Status: "active", Credential: "111222", PersonalToken: "PTDELETEMEMBER000000000000000003"}
	if err := db.Create(&again).Error; err != nil {
		t.Fatalf("删除后编号与账号应可重新使用: %v", err)
	}
	w = doDelete(m.ID)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "成员不存在") {
		t.Fatalf("重复删除应返回不存在: status=%d body=%s", w.Code, w.Body.String())
	}
}
