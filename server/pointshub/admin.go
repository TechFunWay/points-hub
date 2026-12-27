package pointshub

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/model"
	"github.com/TechFunWay/fungo/core/response"
	fungouser "github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminProfile 是应用内管理员的资料：底座 users 只管登录凭据与超管唯一性，
// 姓名与逐格权限放这张表，让「超管 + 多个受限管理员」与底座的单超管纪律不冲突。
type AdminProfile struct {
	UserID      uint       `gorm:"primaryKey" json:"user_id"`
	Name        string     `gorm:"size:64" json:"name"`
	PermsJSON   string     `gorm:"type:text" json:"-"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (AdminProfile) TableName() string { return "pointshub_admin_profiles" }

func init() {
	model.Register(model.Spec{Table: "pointshub_admin_profiles", Owner: "app", Bundle: model.BundleAdvisory,
		Comment: "应用内管理员资料与逐格权限"})
}

type permDef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// 权限格与前端「管理员权限」页一一对应；超管持 * 全权限且不可削减。
var permDefs = []permDef{
	{Key: "member.view", Name: "查看成员与流水"},
	{Key: "member.edit", Name: "新增/停用/导入成员"},
	{Key: "ledger.write", Name: "录入奖惩积分"},
	{Key: "redemption.review", Name: "审核与发放兑换"},
	{Key: "reward.manage", Name: "维护权益与库存"},
	{Key: "config.edit", Name: "修改业务配置与模板"},
	{Key: "system.manage", Name: "管理员与数据库迁移"},
	{Key: "audit.view", Name: "查看审计记录"},
}

func knownPerm(key string) bool {
	for _, p := range permDefs {
		if p.Key == key {
			return true
		}
	}
	return false
}

// retiredAdminPerm 返回已收回、不再允许授予普通管理员的权限。
// backup.manage 自 2026-12-27 起只属于超级管理员，升级时从旧管理员资料里清掉。
func retiredAdminPerm(key string) bool {
	return key == "backup.manage"
}

// stripRetiredAdminPerms 清理历史管理员资料里已收回的权限，避免升级后仍显示/残留。
func stripRetiredAdminPerms(db *gorm.DB) error {
	var profiles []AdminProfile
	if err := db.Find(&profiles).Error; err != nil {
		return err
	}
	for i := range profiles {
		old := permsOf(profiles[i])
		next := make([]string, 0, len(old))
		changed := false
		for _, k := range old {
			if retiredAdminPerm(k) {
				changed = true
				continue
			}
			next = append(next, k)
		}
		if !changed {
			continue
		}
		b, _ := json.Marshal(next)
		if err := db.Model(&AdminProfile{}).Where("user_id = ?", profiles[i].UserID).Update("perms_json", string(b)).Error; err != nil {
			return err
		}
	}
	return nil
}

// requireBackupSuperAdmin 备份与恢复仅超级管理员可用，必须挂在 requireAdmin 之后。
func requireBackupSuperAdmin(c *gin.Context) {
	if c.GetString("role") != "super" {
		response.ErrorForbidden(c, "只有超级管理员可以使用备份与恢复功能")
		c.Abort()
		return
	}
	c.Next()
}

// hasAdminProfile 判断某个底座账号是不是本应用创建的管理员。
// isSuperAdminUser 超级管理员只认唯一槽位（super_admin_slot 非空）。
// 不看 role=admin 本身：旧版按飞牛管理员身份授过 role=admin 但没有槽位的账号不算超管。
func isSuperAdminUser(u *database.User) bool {
	return u != nil && u.Role == "admin" && u.SuperAdminSlot != nil
}

func hasAdminProfile(db *gorm.DB, userID uint) bool {
	var p AdminProfile
	if err := db.Where("user_id = ?", userID).First(&p).Error; err != nil {
		return false
	}
	return len(permsOf(p)) > 0
}

func permsOf(p AdminProfile) []string {
	out := []string{}
	if strings.TrimSpace(p.PermsJSON) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(p.PermsJSON), &out)
	return out
}

func hasPerm(p AdminProfile, need string) bool {
	if need == "" {
		return true
	}
	for _, k := range permsOf(p) {
		if k == "*" || k == need {
			return true
		}
	}
	return false
}

// requireAdmin 应用内管理面守卫：超管（底座 role=admin）全权限，其余按 AdminProfile 的权限格放行。
// 挂在 SetupAuth（已登录组）上再按权限格细分，是因为底座 SetupAdmin 只认唯一超管，
// 装不下「按需勾选权限的管理员」；只认 Bearer JWT，不依赖任何服务端会话。
func requireAdmin(db *gorm.DB, need string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 三条通道取令牌：直连端口用 Authorization，飞牛网关域用 Cookie / X-App-Token
		// （网关会把 Authorization 当成它自己的凭证吃掉，见 session_channel.go）。
		token := sessionToken(c, adminCookieName)
		if token == "" {
			response.ErrorUnauthorized(c, "请先登录后台")
			c.Abort()
			return
		}
		uid, _, _, ver, err := auth.ParseToken(token, jwtSecretOf(db))
		if err != nil || uid == 0 {
			response.ErrorUnauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}
		var u database.User
		if err := db.First(&u, uid).Error; err != nil || u.Status != 1 || u.AuthVersion != ver {
			response.ErrorUnauthorized(c, "账号已停用或登录已过期")
			c.Abort()
			return
		}
		c.Set("userID", u.ID)
		c.Set("username", u.Username)
		if isSuperAdminUser(&u) {
			c.Set("role", "super")
			c.Set("adminRole", "super")
			c.Next()
			return
		}
		p := ensureProfile(db, &u)
		if !isSuperAdminUser(&u) && len(permsOf(p)) == 0 {
			response.ErrorForbidden(c, "该账号还没有后台权限，请让超级管理员在「管理员权限」里授予权限")
			c.Abort()
			return
		}
		if !hasPerm(p, need) {
			response.ErrorForbidden(c, "当前管理员没有被授予该操作权限")
			c.Abort()
			return
		}
		c.Set("role", "admin")
		c.Set("adminRole", "admin")
		c.Next()
	}
}

func currentAdmin(c *gin.Context, db *gorm.DB) (*database.User, AdminProfile, bool) {
	uid := c.GetUint("userID")
	var u database.User
	if err := db.First(&u, uid).Error; err != nil {
		response.ErrorUnauthorized(c, "账号不存在")
		return nil, AdminProfile{}, false
	}
	return &u, ensureProfile(db, &u), true
}

// adminUserView 管理端账号视图：绝不带密码哈希与安全答案。
func adminUserView(db *gorm.DB, u *database.User) gin.H {
	p := ensureProfile(db, u)
	role := "admin"
	rawPerms := permsOf(p)
	perms := make([]string, 0, len(rawPerms))
	for _, k := range rawPerms {
		if !retiredAdminPerm(k) {
			perms = append(perms, k)
		}
	}
	name := p.Name
	if isSuperAdminUser(u) {
		role = "super"
		perms = []string{"*"}
		if strings.TrimSpace(name) == "" {
			name = "超级管理员"
		}
	} else if len(perms) == 0 {
		role = "user"
	}
	status := "disabled"
	if u.Status == 1 {
		status = "active"
	}
	qs := adminSecurityQuestionTexts(db, u.ID)
	hasQ := len(qs) > 0
	q := ""
	if hasQ {
		q = qs[0]
	}
	return gin.H{
		"id": u.ID, "username": u.Username, "name": name, "role": role, "perms": perms,
		"status": status, "last_login_at": p.LastLoginAt, "created_at": u.CreatedAt,
		"has_security_question": hasQ, "security_question": q,
		"security_questions": qs, "security_question_count": len(qs),
		"has_password": u.Password != "", "email": u.Email, "phone": u.Phone,
		"fnos_bound": u.FnOSUserID != nil,
	}
}

// ---- 个人中心 ----

// handleAdminProfileAccount 给「纯飞牛账号」（跳过建号后没有密码的管理员）补上
// 本地账号：用户名、密码、邮箱、手机号。已经设过密码的账号走修改密码接口。
func handleAdminProfileAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Email    string `json:"email"`
			Phone    string `json:"phone"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if req.Password == "" {
			response.ErrorBadRequest(c, "请设置登录密码")
			return
		}
		result, err := fungouser.SetLocalAccount(db, u.ID, req.Username, req.Password, req.Email, req.Phone)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		audit.Log(db, c, "pointshub_admin_account_update", "admin_user", u.ID, "修改本人本地账号登录信息")
		response.Success(c, result)
	}
}

func handleAdminProfile(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		view := adminUserView(db, u)
		view["password_min_length"] = sysInt(db, "admin_password_min_length", 6)
		response.Success(c, view)
	}
}

// handleAdminPassword 是登录后的自助修改密码：当前会话已通过登录鉴权，
// 不再要求输入旧密码——飞牛授权登录的账号可能根本没有设置过本地密码或早已忘记，
// 强制旧密码会把这类账号锁在「有本地密码但改不了」的死结里。old_password 字段
// 仍允许传（兼容旧客户端），但不再校验。
func handleAdminPassword(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		var req struct {
			OldPassword string `json:"old_password"`
			NewPassword string `json:"new_password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		min := sysInt(db, "admin_password_min_length", 6)
		if !validPassword(req.NewPassword, min) {
			response.ErrorBadRequest(c, "新密码至少 "+itoa(min)+" 位")
			return
		}
		hash, err := auth.HashPassword(req.NewPassword)
		if err != nil {
			response.ErrorInternal(c, "修改失败，请重试")
			return
		}
		// 只改密码、不动 auth_version：前端约定「修改密码后当前登录状态保持有效」。
		if err := db.Model(&database.User{}).Where("id = ?", u.ID).Update("password", hash).Error; err != nil {
			response.ErrorInternal(c, "修改失败，请重试")
			return
		}
		audit.Log(db, c, "pointshub_admin_password", "admin_user", u.ID, "修改本人登录密码")
		response.Success(c, gin.H{"ok": true})
	}
}

// ---- 管理员与权限 ----
// ---- 管理员与权限 ----

var usernamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{2,19}$`)

func handleAdminUsers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var users []database.User
		db.Order("id ASC").Find(&users)
		items := make([]gin.H, 0, len(users))
		// 列表包含普通用户（role=user、无权限），超级管理员可在这里勾选权限授予后台权限。
		for i := range users {
			items = append(items, adminUserView(db, &users[i]))
		}
		response.Success(c, gin.H{
			"items":   items,
			"perms":   permDefs,
			"me_role": c.GetString("role"),
			"roles":   []gin.H{{"key": "super", "name": "超管"}, {"key": "admin", "name": "管理员"}},
		})
	}
}

// requireSuperAdmin 管理员账号体系（建号/改权限/停用/删号/重置密码）只允许超级管理员操作，
// 避免普通管理员勾上 system.manage 后互相建号或删号。
func requireSuperAdmin(c *gin.Context) bool {
	if c.GetString("role") == "super" {
		return true
	}
	response.ErrorForbidden(c, "只有超级管理员可以管理管理员账号")
	return false
}

func handleCreateAdminUser(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireSuperAdmin(c) {
			return
		}
		var req struct {
			Username string   `json:"username"`
			Name     string   `json:"name"`
			Password string   `json:"password"`
			Role     string   `json:"role"`
			Perms    []string `json:"perms"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		username := database.NormalizeUsername(req.Username)
		if !usernamePattern.MatchString(username) {
			response.ErrorBadRequest(c, "账号需 3-20 位字母数字下划线，且以字母开头")
			return
		}
		if req.Role == "super" {
			response.ErrorBadRequest(c, "超管唯一，不能新建第二个超管")
			return
		}
		min := sysInt(db, "admin_password_min_length", 6)
		if min < 8 {
			min = 8
		}
		if !validPassword(req.Password, min) {
			response.ErrorBadRequest(c, "初始密码至少 "+itoa(min)+" 位")
			return
		}
		for _, k := range req.Perms {
			if !knownPerm(k) {
				response.ErrorBadRequest(c, "未知权限： "+k)
				return
			}
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = req.Username
		}
		if len(req.Perms) == 0 {
			response.ErrorBadRequest(c, "至少勾选一项权限")
			return
		}
		var exist database.User
		if err := db.Where("username = ?", username).First(&exist).Error; err == nil {
			response.ErrorBadRequest(c, "账号已存在")
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			response.ErrorInternal(c, "创建失败，请重试")
			return
		}
		permsJSON, _ := json.Marshal(req.Perms)
		u := database.User{Username: username, Password: hash, Role: "user", Status: 1, APIKey: auth.GenerateAPIKey(), AuthVersion: 1}
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&u).Error; err != nil {
				return err
			}
			return tx.Create(&AdminProfile{UserID: u.ID, Name: name, PermsJSON: string(permsJSON)}).Error
		})
		if err != nil {
			response.ErrorInternal(c, "创建失败，请重试")
			return
		}
		audit.Log(db, c, "pointshub_user_create", "admin_user", u.ID,
			fmt.Sprintf("新增管理员 %s（%s），权限：%s", name, username, strings.Join(req.Perms, "、")))
		response.Success(c, adminUserView(db, &u))
	}
}

func findAdminUser(db *gorm.DB, c *gin.Context) (*database.User, AdminProfile, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.ErrorBadRequest(c, "账号 ID 无效")
		return nil, AdminProfile{}, false
	}
	var u database.User
	if err := db.First(&u, id).Error; err != nil {
		response.ErrorNotFound(c, "账号不存在")
		return nil, AdminProfile{}, false
	}
	if isSuperAdminUser(&u) {
		response.ErrorForbidden(c, "超管账号不可修改")
		return nil, AdminProfile{}, false
	}
	var p AdminProfile
	if err := db.Where("user_id = ?", u.ID).First(&p).Error; err != nil {
		response.ErrorNotFound(c, "该账号不是本应用管理员")
		return nil, AdminProfile{}, false
	}
	return &u, p, true
}

func handleUpdateAdminUser(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireSuperAdmin(c) {
			return
		}
		u, oldProfile, ok := findAdminUser(db, c)
		if !ok {
			return
		}
		oldName, oldPerms := oldProfile.Name, permsOf(oldProfile)
		oldStatus := u.Status
		var req struct {
			Name   *string   `json:"name"`
			Perms  *[]string `json:"perms"`
			Status *string   `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
				if err := tx.Model(&AdminProfile{}).Where("user_id = ?", u.ID).Update("name", strings.TrimSpace(*req.Name)).Error; err != nil {
					return err
				}
			}
			if req.Perms != nil {
				for _, k := range *req.Perms {
					if !knownPerm(k) {
						return fmt.Errorf("未知权限：%s", k)
					}
				}
				if len(*req.Perms) == 0 {
					return errors.New("至少保留一项权限")
				}
				b, _ := json.Marshal(*req.Perms)
				if err := tx.Model(&AdminProfile{}).Where("user_id = ?", u.ID).Update("perms_json", string(b)).Error; err != nil {
					return err
				}
			}
			if req.Status != nil && (*req.Status == "active" || *req.Status == "disabled") {
				status := 0
				if *req.Status == "active" {
					status = 1
				}
				if err := tx.Model(&database.User{}).Where("id = ?", u.ID).Update("status", status).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		db.First(u, u.ID)
		changes := []string{}
		if req.Name != nil && strings.TrimSpace(*req.Name) != "" && strings.TrimSpace(*req.Name) != oldName {
			changes = append(changes, fmt.Sprintf("姓名：%s → %s", oldName, strings.TrimSpace(*req.Name)))
		}
		if req.Perms != nil {
			newPerms := *req.Perms
			if strings.Join(oldPerms, "、") != strings.Join(newPerms, "、") {
				changes = append(changes, fmt.Sprintf("权限：%s → %s", strings.Join(oldPerms, "、"), strings.Join(newPerms, "、")))
			}
		}
		if req.Status != nil && (*req.Status == "active" || *req.Status == "disabled") {
			newStatus := 0
			if *req.Status == "active" {
				newStatus = 1
			}
			if newStatus != oldStatus {
				label := func(v int) string {
					if v == 1 {
						return "正常"
					}
					return "停用"
				}
				changes = append(changes, fmt.Sprintf("状态：%s → %s", label(oldStatus), label(newStatus)))
			}
		}
		if len(changes) > 0 {
			audit.Log(db, c, "pointshub_user_update", "admin_user", u.ID,
				fmt.Sprintf("修改管理员 %s（%s）：%s", adminUserView(db, u)["name"], u.Username, strings.Join(changes, "；")))
		}
		response.Success(c, adminUserView(db, u))
	}
}

func handleDeleteAdminUser(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireSuperAdmin(c) {
			return
		}
		u, p, ok := findAdminUser(db, c)
		if !ok {
			return
		}
		if u.ID == c.GetUint("userID") {
			response.ErrorBadRequest(c, "不能删除自己的账号")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("user_id = ?", u.ID).Delete(&AdminProfile{}).Error; err != nil {
				return err
			}
			if err := tx.Where("user_id = ?", u.ID).Delete(&database.SecurityQuestion{}).Error; err != nil {
				return err
			}
			return tx.Delete(&database.User{}, u.ID).Error
		})
		if err != nil {
			response.ErrorInternal(c, "删除失败")
			return
		}
		audit.Log(db, c, "pointshub_user_delete", "admin_user", u.ID,
			fmt.Sprintf("删除管理员 %s（%s）", p.Name, u.Username))
		response.Success(c, gin.H{"ok": true})
	}
}

func handleResetAdminPassword(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireSuperAdmin(c) {
			return
		}
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.ErrorBadRequest(c, "账号 ID 无效")
			return
		}
		var u database.User
		if err := db.First(&u, id).Error; err != nil {
			response.ErrorNotFound(c, "账号不存在")
			return
		}
		var req struct {
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if !validPassword(req.Password, 8) {
			response.ErrorBadRequest(c, "新密码至少 8 位")
			return
		}
		if err := userResetPassword(db, u.ID, req.Password); err != nil {
			response.ErrorInternal(c, "重置失败")
			return
		}
		audit.Log(db, c, "pointshub_user_reset_password", "admin_user", u.ID,
			fmt.Sprintf("重置管理员 %s 的登录密码", u.Username))
		response.Success(c, gin.H{"ok": true})
	}
}

func userResetPassword(db *gorm.DB, userID uint, password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return db.Model(&database.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"password":     hash,
		"auth_version": gorm.Expr("auth_version + 1"),
	}).Error
}
