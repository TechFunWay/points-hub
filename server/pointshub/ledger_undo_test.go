package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/gin-gonic/gin"
)

func undoResp(t *testing.T, w *httptest.ResponseRecorder) (int, map[string]interface{}, string) {
	t.Helper()
	var out struct {
		Code    int                    `json:"code"`
		Message string                 `json:"message"`
		Data    map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %d %q: %v", w.Code, w.Body.String(), err)
	}
	return out.Code, out.Data, out.Message
}

func TestUndoLedgerRecalculatesAndBlocksRelatedData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newConfigTestDB(t)

	m := Member{Code: "U001", Name: "撤销测试", GroupName: "测试组", Status: "active", Credential: "123456", PersonalToken: "PTUNDOTESTTOKEN0000000000000000AA"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}
	rid := uint(99)
	now := time.Now()
	rows := []Ledger{
		{MemberID: m.ID, Delta: 10, Category: "奖励加分", Reason: "录错加分", Source: "admin_manual", OccurredAt: now},
		{MemberID: m.ID, Delta: -4, Category: "处罚扣分", Reason: "录错扣分", Source: "admin_manual", OccurredAt: now.Add(time.Second)},
		{MemberID: m.ID, Delta: 3, Category: "奖励加分", Reason: "导入加分", Source: "import", OccurredAt: now.Add(2 * time.Second)},
		{MemberID: m.ID, Delta: -2, Category: "redeem", Reason: "兑换 测试礼品 ×1", Source: "redeem", RedemptionID: &rid, OccurredAt: now.Add(3 * time.Second)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	if got := balanceOf(db, m.ID); got != 7 {
		t.Fatalf("初始余额 = %d, want 7", got)
	}
	// 默认配置允许负分；先关闭以验证「已被使用的积分不能直接撤成负余额」的拦截。
	if err := db.Model(&businessconfig.Entity{}).Where("key = ?", "allow_negative").Update("value", "false").Error; err != nil {
		t.Fatalf("update allow_negative false: %v", err)
	}

	router := gin.New()
	router.GET("/ledger", handleListLedger(db))
	router.DELETE("/ledger/:id", handleUndoLedger(db))
	doDelete := func(id uint) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/ledger/"+itoa(int(id)), nil)
		router.ServeHTTP(w, req)
		return w
	}

	// 列表返回撤销可用性与提示：手工/导入可撤销，兑换流水不可直接撤销。
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ledger?page=1&size=20", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var listOut struct {
		Data struct {
			Items []map[string]interface{} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listOut); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	for _, it := range listOut.Data.Items {
		src, _ := it["source"].(string)
		can, _ := it["can_undo"].(bool)
		if src == "redeem" {
			if can || !strings.Contains(it["undo_reason"].(string), "兑换审核") {
				t.Fatalf("兑换流水应标记不可撤销并说明去兑换审核: %+v", it)
			}
		} else if !can {
			t.Fatalf("手工/导入流水应可撤销: %+v", it)
		}
	}

	// 1. 撤销加分会让已被使用的余额变负：默认不允许负分，应拦截且余额不变。
	w = doDelete(rows[0].ID)
	code, _, msg := undoResp(t, w)
	if w.Code != 422 || code != CodeLedgerUndoBlocked || !strings.Contains(msg, "余额会变成 -3 分") {
		t.Fatalf("余额变负应被拦截: status=%d code=%d msg=%q", w.Code, code, msg)
	}
	if got := balanceOf(db, m.ID); got != 7 {
		t.Fatalf("拦截后余额 = %d, want 7", got)
	}

	// 2. 撤销扣分：余额加回 4 分；软删除保留原行，但普通查询不再返回。
	w = doDelete(rows[1].ID)
	code, data, msg := undoResp(t, w)
	if w.Code != http.StatusOK || code != 0 {
		t.Fatalf("撤销扣分失败: status=%d code=%d msg=%q", w.Code, code, msg)
	}
	if got := int(data["balance"].(float64)); got != 11 {
		t.Fatalf("撤销后返回余额 = %d, want 11", got)
	}
	if got := balanceOf(db, m.ID); got != 11 {
		t.Fatalf("撤销后实际余额 = %d, want 11", got)
	}
	var archived Ledger
	if err := db.Unscoped().First(&archived, rows[1].ID).Error; err != nil || !archived.DeletedAt.Valid {
		t.Fatalf("撤销应软删除保留原始记录: err=%v deleted=%v", err, archived.DeletedAt.Valid)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ledger?q="+"录错扣分", nil))
	if strings.Contains(w.Body.String(), "录错扣分") {
		t.Fatalf("已撤销记录不应再出现在流水列表: %s", w.Body.String())
	}

	// 3. 重复撤销同一条应提示已撤销，不会二次改动余额。
	w = doDelete(rows[1].ID)
	_, _, msg = undoResp(t, w)
	if w.Code != http.StatusNotFound || !strings.Contains(msg, "已撤销") {
		t.Fatalf("重复撤销应返回已撤销提示: status=%d msg=%q", w.Code, msg)
	}
	if got := balanceOf(db, m.ID); got != 11 {
		t.Fatalf("重复撤销不应改余额: %d", got)
	}

	// 4. 导入流水同样可撤销。
	w = doDelete(rows[2].ID)
	code, data, msg = undoResp(t, w)
	if w.Code != http.StatusOK || code != 0 || int(data["balance"].(float64)) != 8 {
		t.Fatalf("撤销导入加分失败: status=%d code=%d msg=%q data=%v", w.Code, code, msg, data)
	}

	// 5. 兑换关联流水不能直接撤销，避免破坏兑换单与库存。
	w = doDelete(rows[3].ID)
	code, _, msg = undoResp(t, w)
	if w.Code != 422 || code != CodeLedgerUndoBlocked || !strings.Contains(msg, "兑换审核") {
		t.Fatalf("兑换流水应被拦截并提示兑换审核: status=%d code=%d msg=%q", w.Code, code, msg)
	}
	if got := balanceOf(db, m.ID); got != 8 {
		t.Fatalf("兑换流水被拦截后余额 = %d, want 8", got)
	}

	// 6. 开启允许负分后，录错加分可以撤销到负余额。
	if err := db.Model(&businessconfig.Entity{}).Where("key = ?", "allow_negative").Update("value", "true").Error; err != nil {
		t.Fatalf("update allow_negative: %v", err)
	}
	w = doDelete(rows[0].ID)
	code, data, msg = undoResp(t, w)
	if w.Code != http.StatusOK || code != 0 || int(data["balance"].(float64)) != -2 {
		t.Fatalf("允许负分后撤销应成功: status=%d code=%d msg=%q data=%v", w.Code, code, msg, data)
	}
}
