package pointshub

import (
	"testing"

	"github.com/TechFunWay/fungo/core/database"
)

func TestAdminUserViewFnosBound(t *testing.T) {
	db := newConfigTestDB(t)
	uid := uint(3001)
	bound := database.User{Username: "bound_case", Password: "x", Role: "user", Status: 1, AuthVersion: 1, FnOSUserID: &uid}
	if err := db.Create(&bound).Error; err != nil {
		t.Fatalf("create bound user: %v", err)
	}
	unbound := database.User{Username: "unbound_case", Password: "x", Role: "user", Status: 1, AuthVersion: 1}
	if err := db.Create(&unbound).Error; err != nil {
		t.Fatalf("create unbound user: %v", err)
	}
	if got := adminUserView(db, &bound)["fnos_bound"]; got != true {
		t.Fatalf("bound 用户 fnos_bound = %v, 期望 true", got)
	}
	if got := adminUserView(db, &unbound)["fnos_bound"]; got != false {
		t.Fatalf("unbound 用户 fnos_bound = %v, 期望 false", got)
	}
}
