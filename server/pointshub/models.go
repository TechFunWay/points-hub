package pointshub

import (
	"time"

	"gorm.io/gorm"
)

// Member 成员（员工/会员/学生，由模板决定称谓）。编号、查询码、个人令牌三凭证齐发：
// 查询码与个人码在新增/导入时一律生成（管理员扫码录分始终可用），密码哈希仅账号密码模式设置。
type Member struct {
	ID            uint   `gorm:"primarykey" json:"id"`
	Code          string `gorm:"size:64;uniqueIndex;not null" json:"code"`
	Account       string `gorm:"size:64;index" json:"account"`
	Name          string `gorm:"size:64;not null" json:"name"`
	GroupName     string `gorm:"size:128;index" json:"group_name"`
	Status        string `gorm:"size:16;index;not null;default:active" json:"status"`
	Credential    string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	PersonalToken string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	PasswordHash  string `gorm:"size:255" json:"-"`
	// Email / Phone 是可选登录名（与账号、编号一起参与登录匹配）：管理员在成员管理里
	// 填写，成员也可以自己在「我的 → 账号设置」里补。用指针是为了没填时落 NULL，
	// 唯一索引允许多个 NULL。
	Email *string `gorm:"size:128;uniqueIndex" json:"email,omitempty"`
	Phone *string `gorm:"size:32;uniqueIndex" json:"phone,omitempty"`
	// FnOSUserID 是飞牛网关注入的 NAS 本地 UID：有它就能用飞牛授权登录进成员端，
	// 没有密码也能进（纯飞牛成员）。
	FnOSUserID *uint     `gorm:"uniqueIndex" json:"-"`
	ExtraJSON  string    `gorm:"type:text" json:"extra_json,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Member) TableName() string { return "pointshub_members" }

// Ledger 积分流水：只增不改；录错时通过后台「撤销」做软删除（DeletedAt），
// 保留原始行供追溯，普通查询与统计自动排除，余额=SUM(delta) 实时聚合，不存冗余。
type Ledger struct {
	ID           uint           `gorm:"primarykey" json:"id"`
	MemberID     uint           `gorm:"index:idx_ledger_member_created,priority:1;not null" json:"member_id"`
	Delta        int            `gorm:"not null" json:"delta"`
	Category     string         `gorm:"size:32;index;not null" json:"category"`
	Reason       string         `gorm:"size:255" json:"reason"`
	Tags         []string       `gorm:"serializer:json;type:text" json:"tags"`
	Source       string         `gorm:"size:32;not null" json:"source"`
	OperatorID   uint           `gorm:"index" json:"operator_id"`
	OperatorName string         `gorm:"size:64" json:"operator_name"`
	RefURI       string         `gorm:"size:128" json:"ref_uri"`
	RedemptionID *uint          `gorm:"index" json:"redemption_id"`
	OccurredAt   time.Time      `gorm:"index;not null" json:"occurred_at"`
	ExtraJSON    string         `gorm:"type:text" json:"extra_json,omitempty"`
	CreatedAt    time.Time      `gorm:"index:idx_ledger_member_created,priority:2" json:"created_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Ledger) TableName() string { return "pointshub_ledger" }

// Reward 权益（实物/券码/资格）。stock 为 NULL 表示不限量；有兑换记录只下架不物删。
type Reward struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	Name      string    `gorm:"size:128;not null" json:"name"`
	Kind      string    `gorm:"size:32;not null;default:physical" json:"kind"`
	Image     string    `gorm:"size:255" json:"image"`
	Cost      int       `gorm:"not null" json:"cost"`
	Stock     *int      `json:"stock"`
	Active    bool      `gorm:"not null;default:true;index" json:"active"`
	ExtraJSON string    `gorm:"type:text" json:"extra_json,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Reward) TableName() string { return "pointshub_rewards" }

// RewardStockLog 礼品出入库明细：正数入库、负数出库（兑换发放或手工出库），append-only。
// Balance 记录变动后的库存，便于逐笔对账；RewardName 为快照，礼品改名后历史仍可读。
type RewardStockLog struct {
	ID           uint      `gorm:"primarykey" json:"id"`
	RewardID     uint      `gorm:"index;not null" json:"reward_id"`
	RewardName   string    `gorm:"size:128" json:"reward_name"`
	Delta        int       `gorm:"not null" json:"delta"`
	Balance      int       `gorm:"not null" json:"balance"`
	Kind         string    `gorm:"size:32;index;not null" json:"kind"` // init | in | out | redeem | edit
	Note         string    `gorm:"size:255" json:"note"`
	OperatorID   uint      `json:"operator_id"`
	OperatorName string    `gorm:"size:64" json:"operator_name"`
	RedemptionID *uint     `gorm:"index" json:"redemption_id"`
	OccurredAt   time.Time `gorm:"index;not null" json:"occurred_at"`
	CreatedAt    time.Time `json:"created_at"`
}

func (RewardStockLog) TableName() string { return "pointshub_reward_stock_logs" }

// Redemption 兑换单：pending→approved|rejected 单向；记录只增不删（可改状态），快照防改名失真。
type Redemption struct {
	ID              uint       `gorm:"primarykey" json:"id"`
	MemberID        uint       `gorm:"index:idx_redemption_member_created,priority:1;not null" json:"member_id"`
	MemberName      string     `gorm:"size:64" json:"member_name"`
	MemberCode      string     `gorm:"size:64" json:"member_code"`
	MemberBalance   int        `json:"member_balance"`
	RewardID        uint       `gorm:"index;not null" json:"reward_id"`
	RewardName      string     `gorm:"size:128;not null" json:"reward_name"`
	CostSnapshot    int        `gorm:"not null" json:"cost_snapshot"`
	Quantity        int        `gorm:"not null;default:1" json:"quantity"`
	TotalCost       int        `gorm:"not null" json:"total_cost"`
	Status          string     `gorm:"size:16;index;not null;default:pending" json:"status"`
	ApplicantRemark string     `gorm:"size:255" json:"applicant_remark"`
	DecidedBy       uint       `json:"decided_by"`
	DecidedByName   string     `gorm:"size:64" json:"decided_by_name"`
	DecidedAt       *time.Time `json:"decided_at"`
	FulfilledAt     *time.Time `json:"fulfilled_at"`
	DecisionRemark  string     `gorm:"size:255" json:"decision_remark"`
	// QrToken 是兑换凭证二维码的一次性令牌：成员兑换提交成功后生成，管理端扫码
	// 核销（确认发放或驳回）后，状态不再是 pending，这张二维码即失效。
	QrToken   *string   `gorm:"size:64;uniqueIndex" json:"qr_token,omitempty"`
	CreatedAt time.Time `gorm:"index:idx_redemption_member_created,priority:2" json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Redemption) TableName() string { return "pointshub_redemptions" }

// CredentialAttempt 凭证失败计数：落库防重启绕过，IP|凭证 维度锁定。
type CredentialAttempt struct {
	ScopeKey    string     `gorm:"size:128;primaryKey" json:"scope_key"`
	FailCount   int        `gorm:"not null;default:0" json:"fail_count"`
	LockedUntil *time.Time `json:"locked_until"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (CredentialAttempt) TableName() string { return "pointshub_cred_attempts" }

// UserPref 账号级外观偏好：scope=admin 时 principal_id 是底座 user.id，scope=member 时是成员 id。
// 三个字段留空表示「继承系统配置」；没有行也等价于全部继承。系统默认值在 system_configs（user_id=0）。
type UserPref struct {
	ID          uint      `gorm:"primaryKey" json:"-"`
	Scope       string    `gorm:"size:16;not null;uniqueIndex:idx_pointshub_user_pref_principal,priority:1" json:"-"`
	PrincipalID uint      `gorm:"not null;uniqueIndex:idx_pointshub_user_pref_principal,priority:2" json:"-"`
	DisplayMode string    `gorm:"size:16;not null;default:''" json:"display_mode"`
	BrandColor  string    `gorm:"size:16;not null;default:''" json:"brand_color"`
	FontScale   string    `gorm:"size:8;not null;default:''" json:"font_scale"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (UserPref) TableName() string { return "pointshub_user_prefs" }
