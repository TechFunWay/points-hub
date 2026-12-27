package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/gin-gonic/gin"
)

// 配置收窄只限制新建或改成未启用类型；历史礼品保留原类型必须能继续编辑。
func TestRewardKindConfigAndExistingRewardEditable(t *testing.T) {
	db := newConfigTestDB(t)

	if label := disabledRewardKindMessage("voucher"); !strings.Contains(label, "「券码」") || !strings.Contains(label, "业务配置") {
		t.Fatalf("未启用类型提示应写清类型名称与配置入口，实际: %s", label)
	}
	// 默认只启用实物。
	fresh := &Reward{Active: true}
	if msg := (rewardPayload{Name: "新券码", Kind: "voucher", Cost: 5}).apply(db, fresh); !strings.Contains(msg, "「券码」") {
		t.Fatalf("默认配置新建券码应被拒并给出友好提示，实际: %q", msg)
	}
	// 历史已存在的券码礼品，配置收窄后仍可编辑名称/积分且保留原类型。
	legacy := Reward{Name: "咖啡券 12 元", Kind: "voucher", Cost: 5, Active: true}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatalf("seed legacy: %v", err)
	}
	if msg := (rewardPayload{Name: "咖啡券 15 元", Kind: "voucher", Cost: 5}).apply(db, &legacy); msg != "" {
		t.Fatalf("历史券码礼品保留原类型应可编辑，实际被拒: %s", msg)
	}
	if msg := (rewardPayload{Name: "咖啡券", Kind: "entitlement", Cost: 5}).apply(db, &legacy); !strings.Contains(msg, "「权益」") {
		t.Fatalf("编辑时改成未启用类型仍应被拒，实际: %q", msg)
	}
	// 在业务配置中启用券码后，新建券码通过。
	if err := db.Model(&businessconfig.Entity{}).Where("key = ?", "reward_kinds").Update("value", `["physical","voucher"]`).Error; err != nil {
		t.Fatalf("update reward_kinds: %v", err)
	}
	if msg := (rewardPayload{Name: "新券码", Kind: "voucher", Cost: 5}).apply(db, &Reward{Active: true}); msg != "" {
		t.Fatalf("启用券码后新建券码应通过，实际: %s", msg)
	}

	// 礼品列表返回 allowed_kinds，前端据此只展示已启用类型。
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/rewards", handleListRewards(db))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/rewards", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("parse list: %v", err)
	}
	data, _ := out["data"].(map[string]interface{})
	kinds, _ := data["allowed_kinds"].([]interface{})
	got := make([]string, 0, len(kinds))
	for _, k := range kinds {
		got = append(got, k.(string))
	}
	if strings.Join(got, ",") != "physical,voucher" {
		t.Fatalf("allowed_kinds = %v，期望 physical,voucher", got)
	}
}
