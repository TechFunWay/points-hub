package pointshub

import (
	"encoding/json"
	"fmt"
	"github.com/TechFunWay/fungo/core/audit"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/version"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 系统配置：只管系统本身（站点、语言包、安全、运维），业务规则在 business_configs。
// 一条配置一行，落 system_configs（user_id=0），与底座 sysconfig 共用一张表但 key 不重叠。
const (
	sysKeySiteName      = "site_name"
	sysKeySessionHour   = "admin_session_hours"
	sysKeyPwdMinLen     = "admin_password_min_length"
	sysKeyLogLevel      = "log_level"
	sysKeyLangPreset    = "lang_preset"
	sysKeyTerms         = "terms"
	sysKeyLoginCaptcha  = "login_captcha_required"
	sysKeyAllowRegister = "allow_register"
	// 审计记录保留策略（系统配置，系统自动执行）：天数与条数均为 0 表示不限制。
	sysKeyAuditRetentionDays  = "audit_retention_days"
	sysKeyAuditRetentionCount = "audit_retention_count"
	// 外观默认值：用户没有设置个人偏好（或某一项留空）时使用这三项。
	sysKeyDisplayMode = "display_mode"
	sysKeyFontScale   = "font_scale"
	sysKeyBrandColor  = "brand_color"
)

var defaultTerms = map[string]string{
	"member": "成员", "group": "分组", "points": "积分", "reward": "礼品", "subtitle": "成员积分与礼品兑换",
}

func sysGet(db *gorm.DB, key, def string) string {
	var row database.SystemConfig
	if err := db.Where(map[string]interface{}{"user_id": 0, "key": key}).First(&row).Error; err != nil {
		return def
	}
	if strings.TrimSpace(row.Value) == "" {
		return def
	}
	return row.Value
}

func sysInt(db *gorm.DB, key string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(sysGet(db, key, strconv.Itoa(def))))
	if err != nil {
		return def
	}
	return n
}

// sysBool 读布尔型系统配置：库里存 "true"/"false"，缺行或值不合法时回默认值。
// 与 sysInt 同一容错口径——坏数据不许把登录链路带崩，只能回落到调用方给的安全默认值。
func sysBool(db *gorm.DB, key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(sysGet(db, key, strconv.FormatBool(def)))) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return def
}

// auditRetentionDays 返回当前生效的审计记录保留天数：未单独设置时沿用原日志保留天数（默认 30 天）。
func auditRetentionDays(db *gorm.DB) int {
	if n := sysInt(db, sysKeyAuditRetentionDays, -1); n >= 0 {
		return n
	}
	if n := sysInt(db, "log_retention_days", 30); n >= 0 {
		return n
	}
	return 30
}

func auditRetentionCount(db *gorm.DB) int {
	if n := sysInt(db, sysKeyAuditRetentionCount, 0); n > 0 {
		return n
	}
	return 0
}

func sysSet(db *gorm.DB, key, value string) error {
	var row database.SystemConfig
	err := db.Where(map[string]interface{}{"user_id": 0, "key": key}).First(&row).Error
	if err == nil {
		return db.Model(&row).Update("value", value).Error
	}
	if err != gorm.ErrRecordNotFound {
		return err
	}
	return db.Create(&database.SystemConfig{UserID: 0, Key: key, Value: value}).Error
}

// normalizeTermsMap 只认五个术语字段，空白回落默认值——与前端 terms.js 同一套口径。
func normalizeTermsMap(raw map[string]interface{}) map[string]string {
	out := map[string]string{}
	for k, def := range defaultTerms {
		v := ""
		if raw != nil {
			if s, ok := raw[k]; ok {
				v = strings.TrimSpace(fmt.Sprintf("%v", s))
			}
		}
		if v == "" {
			v = def
		}
		out[k] = v
	}
	return out
}

func systemConfigView(db *gorm.DB) gin.H {
	terms := defaultTerms
	var row database.SystemConfig
	if err := db.Where(map[string]interface{}{"user_id": 0, "key": sysKeyTerms}).First(&row).Error; err == nil && strings.TrimSpace(row.Value) != "" {
		var parsed map[string]interface{}
		if json.Unmarshal([]byte(row.Value), &parsed) == nil {
			terms = normalizeTermsMap(parsed)
		}
	}
	return gin.H{
		sysKeySiteName:            sysGet(db, sysKeySiteName, "积分管家"),
		sysKeySessionHour:         sysInt(db, sysKeySessionHour, 12),
		sysKeyPwdMinLen:           sysInt(db, sysKeyPwdMinLen, 6),
		sysKeyLogLevel:            sysGet(db, sysKeyLogLevel, "info"),
		sysKeyLangPreset:          sysGet(db, sysKeyLangPreset, "general"),
		sysKeyLoginCaptcha:        loginCaptchaRequired(db),
		sysKeyAllowRegister:       sysBool(db, sysKeyAllowRegister, false),
		sysKeyAuditRetentionDays:  auditRetentionDays(db),
		sysKeyAuditRetentionCount: auditRetentionCount(db),
		sysKeyTerms:               terms,
		sysKeyDisplayMode:         systemDisplayMode(db),
		sysKeyFontScale:           systemFontScale(db),
		sysKeyBrandColor:          systemBrandColor(db),
		// 运维/关于分组只读展示：真实运行参数，避免页面上写死一份假数据。
		"data_dir": config.C.DataDir,
		"port":     config.C.Port,
		"version":  version.Version,
		"timezone": time.Now().Location().String(),
	}
}

func handleSystemConfigs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		response.Success(c, systemConfigView(db))
	}
}

func handleSystemConfigsUpdate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Items []struct {
				Key   string          `json:"key"`
				Value json.RawMessage `json:"value"`
			} `json:"items"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
			response.ErrorBadRequest(c, "没有要保存的配置项")
			return
		}
		type pair struct{ key, value string }
		pending := make([]pair, 0, len(req.Items))
		changedKeys := make([]string, 0, len(req.Items))
		for _, item := range req.Items {
			changedKeys = append(changedKeys, item.Key)
		}
		var termsToSync map[string]string
		retentionChanged := false
		for _, item := range req.Items {
			switch item.Key {
			case sysKeySiteName:
				var s string
				if json.Unmarshal(item.Value, &s) != nil || strings.TrimSpace(s) == "" {
					response.ErrorBadRequest(c, "站点名称不能为空")
					return
				}
				if len([]rune(s)) > 20 {
					response.ErrorBadRequest(c, "站点名称不能超过 20 个字")
					return
				}
				pending = append(pending, pair{item.Key, strings.TrimSpace(s)})
			case sysKeySessionHour:
				n := readInt(item.Value)
				if n < 1 || n > 720 {
					response.ErrorBadRequest(c, "管理员登录有效期需在 1-720 小时之间")
					return
				}
				pending = append(pending, pair{item.Key, itoa(n)})
			case sysKeyPwdMinLen:
				n := readInt(item.Value)
				if n < 6 || n > 32 {
					response.ErrorBadRequest(c, "管理员密码最小长度需在 6-32 之间")
					return
				}
				pending = append(pending, pair{item.Key, itoa(n)})
			case sysKeyLogLevel:
				var s string
				_ = json.Unmarshal(item.Value, &s)
				switch s {
				case "error", "warn", "info", "debug":
				default:
					response.ErrorBadRequest(c, "日志级别不合法")
					return
				}
				pending = append(pending, pair{item.Key, s})
			case sysKeyLangPreset:
				var s string
				_ = json.Unmarshal(item.Value, &s)
				pending = append(pending, pair{item.Key, strings.TrimSpace(s)})
			case sysKeyAllowRegister:
				b, ok := readBool(item.Value)
				if !ok {
					response.ErrorBadRequest(c, "是否允许注册开关只能填「允许」或「不允许」")
					return
				}
				pending = append(pending, pair{item.Key, strconv.FormatBool(b)})
			case sysKeyLoginCaptcha:
				b, ok := readBool(item.Value)
				if !ok {
					response.ErrorBadRequest(c, "登录验证码开关只能填「需要」或「不需要」")
					return
				}
				pending = append(pending, pair{item.Key, strconv.FormatBool(b)})
			case sysKeyTerms:
				var raw map[string]interface{}
				if json.Unmarshal(item.Value, &raw) != nil {
					response.ErrorBadRequest(c, "文案语言包格式不正确")
					return
				}
				terms := normalizeTermsMap(raw)
				b, _ := json.Marshal(terms)
				pending = append(pending, pair{item.Key, string(b)})
				termsToSync = terms
			case sysKeyDisplayMode:
				var s string
				if json.Unmarshal(item.Value, &s) != nil || normalizeDisplayMode(s) == "" {
					response.ErrorBadRequest(c, "系统默认显示模式只能是跟随系统、亮色或暗色")
					return
				}
				pending = append(pending, pair{item.Key, normalizeDisplayMode(s)})
			case sysKeyFontScale:
				var s string
				if json.Unmarshal(item.Value, &s) != nil || normalizeFontScale(s) == "" {
					response.ErrorBadRequest(c, "系统默认界面字号只能是标准、较大或大")
					return
				}
				pending = append(pending, pair{item.Key, normalizeFontScale(s)})
			case sysKeyBrandColor:
				var s string
				if json.Unmarshal(item.Value, &s) != nil || normalizeBrandColor(s) == "" {
					response.ErrorBadRequest(c, "系统默认品牌主题色不合法")
					return
				}
				pending = append(pending, pair{item.Key, normalizeBrandColor(s)})
			case sysKeyAuditRetentionDays:
				n, ok := readStrictInt(item.Value)
				if !ok || n < 0 || n > 36500 {
					response.ErrorBadRequest(c, "审计记录保留天数需为 0-36500 之间的整数（0 表示永久保留）")
					return
				}
				pending = append(pending, pair{item.Key, itoa(n)})
				retentionChanged = true
			case sysKeyAuditRetentionCount:
				n, ok := readStrictInt(item.Value)
				if !ok || n < 0 || n > 100000000 {
					response.ErrorBadRequest(c, "审计记录保留条数需为 0-100000000 之间的整数（0 表示不限制）")
					return
				}
				pending = append(pending, pair{item.Key, itoa(n)})
				retentionChanged = true
			default:
				response.ErrorBadRequest(c, "未知系统配置项："+item.Key)
				return
			}
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			for _, p := range pending {
				if err := sysSet(tx, p.key, p.value); err != nil {
					return err
				}
			}
			if termsToSync != nil {
				// 语言包是唯一展示来源：系统配置写一份，业务配置同步镜像，成员端读同一份。
				b, _ := json.Marshal(termsToSync)
				if err := setBusinessValue(tx, "terms", b); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			response.ErrorInternal(c, "保存系统配置失败")
			return
		}
		audit.Log(db, c, "pointshub_system_config_update", "config", 0, "修改系统配置："+strings.Join(changedKeys, "、"))
		if retentionChanged {
			// 保存审计保留策略后立即按新规则自动清理一次，无需等每日定时任务。
			audit.RunCleanup(db)
		}
		response.Success(c, systemConfigView(db))
	}
}

// readStrictInt 只接受 JSON 整数；小数、字符串与 null 都判为非法，避免保留策略被静默截断。
func readStrictInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	return n, true
}

func readInt(raw json.RawMessage) int {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return int(f)
	}
	return 0
}

// readBool 兼容前端两种写法：JSON 布尔 true/false，以及字符串 "true"/"false"。
// 其它取值一律判为非法（第二个返回值为 false），避免脏值被当成开关。
// null 必须显式拒绝：encoding/json 把 null 解进 bool 不报错、只留零值 false，
// 不挡就会让「漏传 value」静默关掉登录验证码。
func readBool(raw json.RawMessage) (bool, bool) {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return false, false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "1", "yes", "on":
			return true, true
		case "false", "0", "no", "off":
			return false, true
		}
	}
	return false, false
}

// setBusinessValue 按注册定义规范化后写业务配置一行；缺行时按默认值补种再改。
func setBusinessValue(db *gorm.DB, key string, raw json.RawMessage) error {
	d, ok := businessconfig.GetDef(key)
	if !ok {
		return fmt.Errorf("配置 %q 未注册", key)
	}
	optsRaw, err := json.Marshal(d.ResolvedOptions())
	if err != nil {
		return err
	}
	canonical, _, err := businessconfig.NormalizeInput(key, string(d.Type), optsRaw, raw)
	if err != nil {
		return err
	}
	var row businessconfig.Entity
	if err := db.Where(map[string]interface{}{"key": key}).First(&row).Error; err != nil {
		if err != gorm.ErrRecordNotFound {
			return err
		}
		defValue, derr := businessconfig.NormalizeDefault(key, string(d.Type), optsRaw, d.DefaultValue())
		if derr != nil {
			return derr
		}
		return db.Create(&businessconfig.Entity{
			Name: d.Name, Key: d.Key, Type: string(d.Type), Value: defValue,
			Options: string(optsRaw), Description: d.Description, Group: d.Group,
			System: d.System, Enabled: d.Enabled, Sort: d.Sort,
		}).Error
	}
	return db.Model(&row).Update("value", canonical).Error
}

// handleAdminBusinessConfigs 是底座 PUT /api/business-configs 的应用内代理：
// 底座把那一路挂在本应用管理员进不去的超管组，这里用同一套校验（NormalizeInput）
// 和「全改或全不改」事务，让受限管理员按 config.edit 权限改值。
func handleAdminBusinessConfigs(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Items []struct {
				Key   string          `json:"key"`
				Value json.RawMessage `json:"value"`
			} `json:"items"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
			response.ErrorBadRequest(c, "没有要保存的配置项")
			return
		}
		for i, item := range req.Items {
			if _, ok := businessconfig.GetDef(item.Key); !ok {
				response.ErrorBadRequest(c, fmt.Sprintf("items[%d]：配置 %q 未注册，不能改", i, item.Key))
				return
			}
			if len(item.Value) == 0 {
				response.ErrorBadRequest(c, fmt.Sprintf("items[%d]：value 不能为空", i))
				return
			}
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			for _, item := range req.Items {
				if err := setBusinessValue(tx, item.Key, item.Value); err != nil {
					return fmt.Errorf("%s：%w", item.Key, err)
				}
			}
			// 业务配置改了术语时，反向同步系统语言包，避免两处展示不一致。
			for _, item := range req.Items {
				if item.Key == "terms" {
					var raw map[string]interface{}
					if json.Unmarshal(item.Value, &raw) == nil {
						b, _ := json.Marshal(normalizeTermsMap(raw))
						if err := sysSet(tx, sysKeyTerms, string(b)); err != nil {
							return err
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			response.ErrorBadRequest(c, "保存失败："+err.Error())
			return
		}
		keys := make([]string, 0, len(req.Items))
		for _, item := range req.Items {
			keys = append(keys, item.Key)
		}
		audit.Log(db, c, "pointshub_config_update", "config", 0, "修改业务配置："+strings.Join(keys, "、"))
		response.Success(c, gin.H{"ok": true})
	}
}
