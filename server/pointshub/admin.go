package pointshub

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/model"
	"github.com/TechFunWay/fungo/core/response"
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
	{Key: "backup.manage", Name: "备份与恢复"},
	{Key: "system.manage", Name: "管理员与数据库迁移"},
}

func knownPerm(key string) bool {
	for _, p := range permDefs {
		if p.Key == key {
			return true
		}
	}
	return false
}

// hasAdminProfile 判断某个底座账号是不是本应用创建的管理员。
func hasAdminProfile(db *gorm.DB, userID uint) bool {
	var n int64
	db.Model(&AdminProfile{}).Where("user_id = ?", userID).Count(&n)
	return n > 0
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
		if u.Role == "admin" {
			c.Set("role", "super")
			c.Set("adminRole", "super")
			c.Next()
			return
		}
		p := ensureProfile(db, &u)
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
	perms := permsOf(p)
	name := p.Name
	if u.Role == "admin" {
		role = "super"
		perms = []string{"*"}
		if strings.TrimSpace(name) == "" {
			name = "超级管理员"
		}
	}
	status := "disabled"
	if u.Status == 1 {
		status = "active"
	}
	var sq database.SecurityQuestion
	hasQ := db.Where("user_id = ?", u.ID).First(&sq).Error == nil && sq.Question1 != ""
	q := ""
	if hasQ {
		q = sq.Question1
	}
	return gin.H{
		"id": u.ID, "username": u.Username, "name": name, "role": role, "perms": perms,
		"status": status, "last_login_at": p.LastLoginAt, "created_at": u.CreatedAt,
		"has_security_question": hasQ, "security_question": q,
	}
}

// ---- 个人中心 ----

func handleAdminProfile(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		view := adminUserView(db, u)
		view["password_min_length"] = sysInt(db, "admin_password_min_length", 10)
		response.Success(c, view)
	}
}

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
		min := sysInt(db, "admin_password_min_length", 10)
		if u.Password == "" || !auth.VerifyPassword(u.Password, req.OldPassword) {
			response.ErrorBadRequest(c, "当前密码不正确")
			return
		}
		if !validPassword(req.NewPassword, min) {
			response.ErrorBadRequest(c, "新密码至少 "+itoa(min)+" 位")
			return
		}
		if req.NewPassword == req.OldPassword {
			response.ErrorBadRequest(c, "新密码不能与当前密码相同")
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
		response.Success(c, gin.H{"ok": true})
	}
}

func handleAdminSecurity(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		var req struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		question := strings.TrimSpace(req.Question)
		answer := strings.TrimSpace(req.Answer)
		if question == "" {
			response.ErrorBadRequest(c, "请选择安全问题")
			return
		}
		if len([]rune(answer)) < 2 {
			response.ErrorBadRequest(c, "答案至少 2 个字符")
			return
		}
		hash, err := auth.HashPassword(strings.ToLower(answer))
		if err != nil {
			response.ErrorInternal(c, "保存失败，请重试")
			return
		}
		var sq database.SecurityQuestion
		if err := db.Where("user_id = ?", u.ID).First(&sq).Error; err == nil {
			if err := db.Model(&sq).Updates(map[string]interface{}{"question1": question, "answer1": hash}).Error; err != nil {
				response.ErrorInternal(c, "保存失败，请重试")
				return
			}
		} else {
			if err := db.Create(&database.SecurityQuestion{UserID: u.ID, Question1: question, Answer1: hash}).Error; err != nil {
				response.ErrorInternal(c, "保存失败，请重试")
				return
			}
		}
		response.Success(c, gin.H{"ok": true, "security_question": question, "has_security_question": true})
	}
}

// ---- 管理员与权限 ----

var usernamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{2,19}$`)

func handleAdminUsers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var users []database.User
		db.Order("id ASC").Find(&users)
		items := make([]gin.H, 0, len(users))
		for i := range users {
			// 只展示超管与本应用的管理员；底座里其它 role=user 的账号不属于本应用后台。
			if users[i].Role != "admin" {
				var cnt int64
				db.Model(&AdminProfile{}).Where("user_id = ?", users[i].ID).Count(&cnt)
				if cnt == 0 {
					continue
				}
			}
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
		min := sysInt(db, "admin_password_min_length", 10)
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
	if u.Role == "admin" {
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
		u, _, ok := findAdminUser(db, c)
		if !ok {
			return
		}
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
		response.Success(c, adminUserView(db, u))
	}
}

func handleDeleteAdminUser(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireSuperAdmin(c) {
			return
		}
		u, _, ok := findAdminUser(db, c)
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
