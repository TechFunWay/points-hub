package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func scanRedemptionForTest(t *testing.T, router *gin.Engine, token string) *httptest.ResponseRecorder {
	t.Helper()
	body := "{\"token\":" + strconvQuote(token) + "}"
	req := httptest.NewRequest(http.MethodPost, "/scan", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestRedemptionQrScanAndInvalidate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newChannelTestDB(t)
	var m Member
	if err := db.Where("code = ?", "A001").First(&m).Error; err != nil {
		t.Fatal(err)
	}
	rw := Reward{Name: "扫码测试礼品", Kind: "physical", Cost: 3, Active: true}
	if err := db.Create(&rw).Error; err != nil {
		t.Fatal(err)
	}
	tok := newRedemptionToken(db)
	r := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, RewardID: rw.ID, RewardName: rw.Name,
		CostSnapshot: rw.Cost, Quantity: 1, TotalCost: rw.Cost, Status: "pending", QrToken: &tok}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.POST("/scan", handleScanRedemption(db))

	// 扫完整链接也能取出令牌。
	w := scanRedemptionForTest(t, router, "http://localhost:8915/#/r/"+tok)
	if w.Code != http.StatusOK {
		t.Fatalf("scan pending status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			ID      uint   `json:"id"`
			Status  string `json:"status"`
			QrValid bool   `json:"qr_valid"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Data.ID != r.ID || resp.Data.Status != "pending" || !resp.Data.QrValid {
		t.Fatalf("unexpected scan payload: %s", w.Body.String())
	}

	// 确认发放后二维码失效。
	done, msg, err := redeemInTx(db, r.ID, 1, "boss", true)
	if done == nil || err != nil {
		t.Fatalf("approve failed: %v %v", msg, err)
	}
	w2 := scanRedemptionForTest(t, router, tok)
	if w2.Code != http.StatusConflict || !strings.Contains(w2.Body.String(), "已失效") {
		t.Fatalf("scan after approve status=%d body=%s", w2.Code, w2.Body.String())
	}

	// 驳回的兑换单同样失效。
	tok2 := newRedemptionToken(db)
	r2 := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, RewardID: rw.ID, RewardName: rw.Name,
		CostSnapshot: rw.Cost, Quantity: 1, TotalCost: rw.Cost, Status: "pending", QrToken: &tok2}
	if err := db.Create(&r2).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&Redemption{}).Where("id = ?", r2.ID).Update("status", "rejected").Error; err != nil {
		t.Fatal(err)
	}
	w3 := scanRedemptionForTest(t, router, tok2)
	if w3.Code != http.StatusConflict || !strings.Contains(w3.Body.String(), "已失效") {
		t.Fatalf("scan after reject status=%d body=%s", w3.Code, w3.Body.String())
	}

	// 不存在的令牌 → 404。
	w4 := scanRedemptionForTest(t, router, "nonexistenttoken1234567890")
	if w4.Code != http.StatusNotFound {
		t.Fatalf("scan unknown status=%d body=%s", w4.Code, w4.Body.String())
	}
}

func TestBackfillRedemptionQrTokens(t *testing.T) {
	db := newChannelTestDB(t)
	var m Member
	db.Where("code = ?", "A001").First(&m)
	legacy := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, RewardID: 1, RewardName: "旧单", TotalCost: 1, Status: "pending"}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	done := Redemption{MemberID: m.ID, MemberName: m.Name, MemberCode: m.Code, RewardID: 1, RewardName: "旧已发", TotalCost: 1, Status: "approved"}
	if err := db.Create(&done).Error; err != nil {
		t.Fatal(err)
	}
	if err := backfillRedemptionQrTokens(db); err != nil {
		t.Fatal(err)
	}
	var got Redemption
	db.First(&got, legacy.ID)
	if got.QrToken == nil || *got.QrToken == "" {
		t.Fatal("pending legacy redemption should get a qr token")
	}
	var gotDone Redemption
	db.First(&gotDone, done.ID)
	if gotDone.QrToken != nil {
		t.Fatal("already handled redemption must not get a qr token")
	}
	before := *got.QrToken
	if err := backfillRedemptionQrTokens(db); err != nil {
		t.Fatal(err)
	}
	db.First(&got, legacy.ID)
	if *got.QrToken != before {
		t.Fatal("backfill must be idempotent")
	}
}
