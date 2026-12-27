package pointshub

import (
	"path/filepath"
	"testing"

	"github.com/TechFunWay/fungo/core/apps"
	"github.com/TechFunWay/fungo/core/database"
)

// 新装实例空库跑完迁移后不得有任何演示成员、礼品或积分流水。
// 首次注册只应创建管理员账号，不应看到「张三 / 李梅 / 王强」等种子数据。
func TestFreshInstallMigrationLeavesNoDemoData(t *testing.T) {
	db, err := database.InitDB(filepath.Join(t.TempDir(), "fresh-install.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := apps.MigrateAll(db); err != nil {
		t.Fatalf("migrate all: %v", err)
	}
	for name, model := range map[string]interface{}{
		"member":     &Member{},
		"reward":     &Reward{},
		"ledger":     &Ledger{},
		"stocklog":   &RewardStockLog{},
		"redemption": &Redemption{},
		"user":       &database.User{},
	} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil {
			t.Fatalf("count %s: %v", name, err)
		}
		if n != 0 {
			t.Fatalf("fresh install migration left %d %s row(s), want 0", n, name)
		}
	}
}
