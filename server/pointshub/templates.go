package pointshub

import (
	"encoding/json"
	"github.com/TechFunWay/fungo/core/audit"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/model"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// TemplateDef 是一套场景模板：只声明「把业务配置写成什么样」，不写任何业务逻辑。
// 套用 = 前端把 Configs 展开成一次 PUT /api/business-configs（底座原子校验+单事务写入），
// 这样模板与业务配置只有一套写入口，不重复实现写值逻辑。
type TemplateDef struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Desc    string                 `json:"desc"`
	Terms   map[string]string      `json:"terms"`
	Configs map[string]interface{} `json:"configs"`
	Builtin bool                   `json:"builtin,omitempty"`
}

// CustomTemplate 是管理员导入的自定义模板；内置模板只存在于代码里，不落这张表。
type CustomTemplate struct {
	ID         string    `gorm:"primarykey;size:64" json:"id"`
	Name       string    `gorm:"size:128;not null" json:"name"`
	Desc       string    `gorm:"size:255" json:"desc"`
	TermsJSON  string    `gorm:"type:text;not null" json:"-"`
	ConfigJSON string    `gorm:"type:text;not null" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (CustomTemplate) TableName() string { return "pointshub_templates" }

func init() {
	model.Register(model.Spec{Table: "pointshub_templates", Owner: "app", Bundle: model.BundleAdvisory,
		Comment: "自定义场景模板（导入的 JSON）"})
}

var builtinTemplates = []TemplateDef{
	{
		ID: "factory-quality", Name: "工厂质量奖惩", Desc: "车间质量奖惩与礼品兑换（原始需求口径，默认模板）", Builtin: true,
		Terms: map[string]string{"member": "员工", "group": "部门", "points": "质量积分", "reward": "礼品", "subtitle": "车间质量奖惩与礼品兑换"},
		Configs: map[string]interface{}{
			"member_login_mode": "query_code", "credential_mode": "query_code", "credential_length": 6, "credential_charset": "digits",
			"credential_exclude_ambiguous": true, "require_code_with_query": false, "password_min_length": 8, "allow_member_set_password": false,
			"allow_negative": true, "stock_enabled": true, "approval_enabled": true, "approval_timing": "on_fulfill",
			"insufficient_policy": "strict", "allow_multi_quantity": true, "reward_kinds": []string{"physical"},
			"member_session_hours": 8, "login_fail_threshold": 5, "login_lock_minutes": 15, "allow_remember_credential": false,
		},
	},
	{
		ID: "member-points", Name: "会员积分", Desc: "门店会员积分与权益兑换（会员号+密码登录，提交即直兑）", Builtin: true,
		Terms: map[string]string{"member": "会员", "group": "门店", "points": "积分", "reward": "礼品/兑换券", "subtitle": "会员积分与权益兑换"},
		Configs: map[string]interface{}{
			"member_login_mode": "account_password", "credential_mode": "account_password", "credential_length": 6, "credential_charset": "digits",
			"credential_exclude_ambiguous": true, "require_code_with_query": false, "password_min_length": 8, "allow_member_set_password": false,
			"allow_negative": false, "stock_enabled": true, "approval_enabled": true, "approval_timing": "on_submit",
			"insufficient_policy": "strict", "allow_multi_quantity": true, "reward_kinds": []string{"physical", "voucher"},
			"member_session_hours": 8, "login_fail_threshold": 5, "login_lock_minutes": 15, "allow_remember_credential": false,
		},
	},
	{
		ID: "enterprise-welfare", Name: "企业福利积分", Desc: "员工激励与福利兑换（保留人工发放确认，权益可含资格类）", Builtin: true,
		Terms: map[string]string{"member": "员工", "group": "部门", "points": "福利积分", "reward": "福利礼品", "subtitle": "员工激励与福利兑换"},
		Configs: map[string]interface{}{
			"member_login_mode": "employee_password", "credential_mode": "query_code", "credential_length": 6, "credential_charset": "digits",
			"credential_exclude_ambiguous": true, "require_code_with_query": false, "password_min_length": 8, "allow_member_set_password": false,
			"allow_negative": false, "stock_enabled": true, "approval_enabled": true, "approval_timing": "on_fulfill",
			"insufficient_policy": "strict", "allow_multi_quantity": true, "reward_kinds": []string{"physical", "voucher", "entitlement"},
			"member_session_hours": 8, "login_fail_threshold": 5, "login_lock_minutes": 15, "allow_remember_credential": false,
		},
	},
}

// customTemplates 读出管理员导入的模板，解析失败的单条跳过（不能因为一条坏数据整页 500）。
func customTemplates(db *gorm.DB) []TemplateDef {
	var rows []CustomTemplate
	db.Order("created_at ASC").Find(&rows)
	out := make([]TemplateDef, 0, len(rows))
	for i := range rows {
		var terms map[string]string
		var configs map[string]interface{}
		if json.Unmarshal([]byte(rows[i].TermsJSON), &terms) != nil || json.Unmarshal([]byte(rows[i].ConfigJSON), &configs) != nil {
			continue
		}
		out = append(out, TemplateDef{ID: rows[i].ID, Name: rows[i].Name, Desc: rows[i].Desc, Terms: terms, Configs: configs})
	}
	return out
}

// handleListTemplates 返回内置与自定义模板，并标记当前生效的一套。
// 判定「当前模板」要同时看成员使用方式、轻入口方式与术语，只看一项会误判。
func handleListTemplates(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		loginMode := businessconfig.String(db, "member_login_mode")
		if loginMode == "" {
			loginMode = "account_password"
		}
		mode := businessconfig.String(db, "credential_mode")
		termMap := businessconfig.JSON(db, "terms")
		curMember, _ := termMap["member"].(string)
		curPoints, _ := termMap["points"].(string)
		all := append(append([]TemplateDef{}, builtinTemplates...), customTemplates(db)...)
		items := make([]gin.H, 0, len(all))
		for _, t := range all {
			active := t.Configs["credential_mode"] == mode &&
				(t.Configs["member_login_mode"] == nil || t.Configs["member_login_mode"] == loginMode) &&
				t.Terms["member"] == curMember && t.Terms["points"] == curPoints
			items = append(items, gin.H{
				"id": t.ID, "name": t.Name, "desc": t.Desc,
				"terms": t.Terms, "configs": t.Configs,
				"builtin": t.Builtin, "active": active,
			})
		}
		response.Success(c, gin.H{"items": items})
	}
}

// handleImportTemplate 导入自定义模板：校验 name/terms/configs 三件套，
// configs 的 key 必须在已注册的业务配置里（写错键名当场拒绝，不落脏数据）。
func handleImportTemplate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Template *TemplateDef `json:"template"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.Template == nil {
			response.ErrorBadRequest(c, "请求体需要 template 字段")
			return
		}
		t := req.Template
		if strings.TrimSpace(t.Name) == "" || len(t.Terms) == 0 || len(t.Configs) == 0 {
			response.ErrorBadRequest(c, "模板 JSON 至少需要 name、terms、configs 三个字段")
			return
		}
		if len(t.Name) > 128 {
			response.ErrorBadRequest(c, "模板名称不能超过 128 字")
			return
		}
		unknown := []string{}
		for k := range t.Configs {
			if _, ok := businessconfig.GetDef(k); !ok {
				unknown = append(unknown, k)
			}
		}
		if len(unknown) > 0 {
			response.ErrorBadRequest(c, "模板包含未知配置键："+strings.Join(unknown, "、"))
			return
		}
		id := strings.TrimSpace(t.ID)
		if id == "" {
			id = "custom-" + itoa(int(time.Now().UnixNano()/1e6))
		}
		termsJSON, _ := json.Marshal(t.Terms)
		configJSON, _ := json.Marshal(t.Configs)
		row := CustomTemplate{ID: id, Name: t.Name, Desc: t.Desc, TermsJSON: string(termsJSON), ConfigJSON: string(configJSON)}
		if row.Desc == "" {
			row.Desc = "自定义导入模板"
		}
		var exist CustomTemplate
		if err := db.First(&exist, "id = ?", id).Error; err == nil {
			if err := db.Model(&exist).Updates(map[string]interface{}{
				"name": row.Name, "desc": row.Desc, "terms_json": row.TermsJSON, "config_json": row.ConfigJSON,
			}).Error; err != nil {
				response.ErrorInternal(c, "保存模板失败")
				return
			}
		} else if err := db.Create(&row).Error; err != nil {
			response.ErrorInternal(c, "保存模板失败")
			return
		}
		audit.Log(db, c, "pointshub_template_import", "config", 0, "导入场景模板："+row.Name+"（"+id+"）")
		for _, item := range customTemplates(db) {
			if item.ID == id {
				response.Success(c, gin.H{"item": gin.H{"id": item.ID, "name": item.Name, "desc": item.Desc, "terms": item.Terms, "configs": item.Configs, "builtin": false}})
				return
			}
		}
		response.Success(c, gin.H{"item": gin.H{"id": id, "name": t.Name, "desc": row.Desc, "terms": t.Terms, "configs": t.Configs, "builtin": false}})
	}
}
