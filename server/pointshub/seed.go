package pointshub

import (
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"gorm.io/gorm"
)

// seedDemoData 空库首启时种演示数据（工厂模板口径），让新装实例开箱就能登录体验；
// 已有成员时不做任何事。演示口令写死 12345678 便于验收，正式使用请在后台重置。
//
// 管理员不再预置固定账号：空库时第一个注册的账号由底座 user.Register 自动成为
// 超级管理员（userCount == 0 → role=admin + 唯一槽位），之后由超级管理员在
// 「管理员权限」里创建其余管理员。
func seedDemoData(db *gorm.DB) error {
	var n int64
	if err := db.Model(&Member{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	// 演示口令 12345678（业务配置要求至少 8 位）；正式使用请在成员管理里重置。
	pw, _ := auth.HashPassword("12345678")
	members := []Member{
		{Code: "A001", Name: "张三", GroupName: "一车间", Status: "active", Credential: "123456", PasswordHash: pw, PersonalToken: newPersonalToken(db)},
		{Code: "A002", Name: "李梅", GroupName: "二车间", Status: "active", Credential: "246810", PasswordHash: pw, PersonalToken: newPersonalToken(db)},
		{Code: "A003", Name: "王强", GroupName: "一车间", Status: "active", Credential: "135790", PasswordHash: pw, PersonalToken: newPersonalToken(db)},
	}
	for i := range members {
		if err := db.Create(&members[i]).Error; err != nil {
			return err
		}
	}
	stock8, stock3 := 8, 3
	rewards := []Reward{
		{Name: "礼品A · 保温杯", Kind: "physical", Cost: 10, Stock: &stock8, Active: true},
		{Name: "咖啡券 12 元", Kind: "voucher", Cost: 5, Stock: nil, Active: true},
		{Name: "五常大米 5kg", Kind: "physical", Cost: 30, Stock: &stock3, Active: true},
	}
	for i := range rewards {
		if err := db.Create(&rewards[i]).Error; err != nil {
			return err
		}
	}
	// 演示流水按最近 7 天分布，概览页的「近 7 天收支」开箱就有形状可看。
	day := func(n, hour int) time.Time {
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), hour, 30, 0, 0, now.Location()).AddDate(0, 0, -n)
	}
	ledgers := []Ledger{
		{MemberID: members[0].ID, Delta: 10, Category: "奖励加分", Reason: "首件合格", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(6, 9)},
		{MemberID: members[1].ID, Delta: 15, Category: "奖励加分", Reason: "良品率达标", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(5, 10)},
		{MemberID: members[2].ID, Delta: 3, Category: "奖励加分", Reason: "合理化建议", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(4, 14)},
		{MemberID: members[0].ID, Delta: -5, Category: "处罚扣分", Reason: "批量不良返工", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(3, 11)},
		{MemberID: members[2].ID, Delta: 8, Category: "奖励加分", Reason: "零缺陷批次", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(2, 15)},
		{MemberID: members[1].ID, Delta: -4, Category: "处罚扣分", Reason: "漏检", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(1, 9)},
		{MemberID: members[2].ID, Delta: 6, Category: "奖励加分", Reason: "工序自检到位", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(0, 8)},
		{MemberID: members[1].ID, Delta: 5, Category: "奖励加分", Reason: "主动上报隐患", Source: "admin_manual", OperatorName: "系统演示", OccurredAt: day(0, 10)},
	}
	for i := range ledgers {
		if err := db.Create(&ledgers[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
