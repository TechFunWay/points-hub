package pointshub

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

// Code 是应用自定义业务码（1001-1099 归底座，应用从 2001 起，见统一接口错误码约定）。
const (
	CodeMemberLocked      = 2001
	CodeMemberBadCred     = 2002
	CodeMemberDisabled    = 2003
	CodeBalanceNotEnough  = 2004
	CodeStockNotEnough    = 2005
	CodeRedemptionHandled = 2006
	CodeCaptchaInvalid    = 2007
	CodeLedgerUndoBlocked = 2008
)

func itoa(v int) string { return strconv.Itoa(v) }

const digitsOnly = "0123456789"
const lettersOnly = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// randFrom 从字符集安全随机取 n 位（crypto/rand）。
func randFrom(charset string, n int) string {
	b := &strings.Builder{}
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			idx = big.NewInt(time.Now().UnixNano() % int64(len(charset)))
		}
		b.WriteByte(charset[idx.Int64()])
	}
	return b.String()
}

// charsetOf 按业务配置组装查询码字符集：digits/letters/mixed，可选排除易混淆。
func charsetOf(db *gorm.DB) string {
	charset, _ := businessconfig.Choice(db, "credential_charset")
	chars := digitsOnly
	switch charset {
	case "letters":
		chars = lettersOnly
	case "mixed":
		chars = digitsOnly + lettersOnly
	}
	if businessconfig.Bool(db, "credential_exclude_ambiguous") {
		var sb strings.Builder
		for _, r := range chars {
			if r == 48 || r == 79 || r == 49 || r == 73 {
				continue
			}
			sb.WriteRune(r)
		}
		chars = sb.String()
	}
	return chars
}

// newCredential 生成查询码：位数与字符集读配置，唯一冲突重试。
func newCredential(db *gorm.DB) string {
	n := businessconfig.Int(db, "credential_length")
	if n < 4 || n > 12 {
		n = 6
	}
	chars := charsetOf(db)
	for attempt := 0; attempt < 50; attempt++ {
		code := randFrom(chars, n)
		var count int64
		if err := db.Model(&Member{}).Where("credential = ?", code).Count(&count).Error; err != nil {
			continue
		}
		if count == 0 {
			return code
		}
	}
	return randFrom(chars, 12)
}

// newPersonalToken 个人码令牌：32 位随机不可猜测；所有成员一律生成，供管理员扫码与个人码登录。
func newPersonalToken(db *gorm.DB) string {
	for attempt := 0; attempt < 50; attempt++ {
		tok := randFrom(digitsOnly+lettersOnly, 32)
		var count int64
		if err := db.Model(&Member{}).Where("personal_token = ?", tok).Count(&count).Error; err != nil {
			continue
		}
		if count == 0 {
			return tok
		}
	}
	return randFrom(digitsOnly+lettersOnly, 48)
}

type memberClaims struct {
	Scope string `json:"scope"`
	Mid   uint   `json:"mid"`
	jwt.RegisteredClaims
}

// jwtSecretOf 与底座同源读取 JWT 密钥（system_configs 里 user_id=0 的 jwt_secret）。
// 不能用 config.C.JWTSecret：它是空的，密钥在启动时写入数据库。
func jwtSecretOf(db *gorm.DB) string {
	var c database.SystemConfig
	if err := db.Where("user_id = ? AND key = ?", 0, "jwt_secret").First(&c).Error; err != nil {
		return ""
	}
	return c.Value
}

func issueMemberToken(db *gorm.DB, m *Member, ttlHours int) (string, error) {
	now := time.Now()
	claims := memberClaims{Scope: "member", Mid: m.ID, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   m.Code,
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(ttlHours) * time.Hour)),
		IssuedAt:  jwt.NewNumericDate(now),
		Issuer:    "pointshub",
	}}
	secret := jwtSecretOf(db)
	if secret == "" {
		return "", fmt.Errorf("JWT 密钥未初始化")
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("签发成员令牌失败: %w", err)
	}
	return tok, nil
}

func parseMemberToken(db *gorm.DB, tokenString string) (*memberClaims, error) {
	parsed, err := jwt.ParseWithClaims(tokenString, &memberClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(jwtSecretOf(db)), nil
	})
	if err != nil || !parsed.Valid {
		return nil, fmt.Errorf("成员令牌无效")
	}
	claims, ok := parsed.Claims.(*memberClaims)
	if !ok || claims.Scope != "member" {
		return nil, fmt.Errorf("成员令牌无效")
	}
	return claims, nil
}

// requireMember 校验成员令牌并注入上下文；停用成员即时失效。
func requireMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 成员同样走三条通道：直连用 Authorization，网关域用 ph_member Cookie / X-App-Token。
		// 成员令牌是 scope=member，与管理员会话不同名不同校验，互相顶替不了。
		token := sessionToken(c, memberCookieName)
		if token == "" {
			response.ErrorUnauthorized(c, "请先查询积分身份")
			c.Abort()
			return
		}
		claims, err := parseMemberToken(db, token)
		if err != nil {
			response.ErrorUnauthorized(c, "登录已过期，请重新查询")
			c.Abort()
			return
		}
		var m Member
		if err := db.First(&m, claims.Mid).Error; err != nil || m.Status != "active" {
			response.ErrorForbidden(c, "成员已停用或不存在")
			c.Abort()
			return
		}
		c.Set("member", &m)
		c.Set("memberID", m.ID)
		c.Next()
	}
}

func memberOf(c *gin.Context) *Member {
	v, ok := c.Get("member")
	if !ok {
		return nil
	}
	m, _ := v.(*Member)
	return m
}

func attemptKey(c *gin.Context, cred string) string {
	return c.ClientIP() + "|" + strings.ToUpper(strings.TrimSpace(cred))
}

func noteFail(db *gorm.DB, key string) (locked bool, minutes int) {
	threshold := businessconfig.Int(db, "login_fail_threshold")
	if threshold < 3 {
		threshold = 5
	}
	lockMin := businessconfig.Int(db, "login_lock_minutes")
	if lockMin < 1 {
		lockMin = 15
	}
	var a CredentialAttempt
	now := time.Now()
	new := false
	if err := db.Where("scope_key = ?", key).First(&a).Error; err != nil {
		a = CredentialAttempt{ScopeKey: key}
		new = true
	}
	if a.LockedUntil != nil && now.Before(*a.LockedUntil) {
		return true, lockMin
	}
	a.FailCount++
	if a.FailCount >= threshold {
		until := now.Add(time.Duration(lockMin) * time.Minute)
		a.LockedUntil = &until
		a.FailCount = 0
		locked = true
	}
	a.UpdatedAt = now
	_ = new
	db.Save(&a)
	return locked, lockMin
}

func clearFails(db *gorm.DB, key string) {
	db.Model(&CredentialAttempt{}).Where("scope_key = ?", key).Updates(map[string]interface{}{"fail_count": 0, "locked_until": nil})
}

// lockedUntil 读取锁定截止时间（未锁定返回 false）。
func lockedUntil(db *gorm.DB, key string) (time.Time, bool) {
	var a CredentialAttempt
	if err := db.Where("scope_key = ?", key).First(&a).Error; err != nil {
		return time.Time{}, false
	}
	if a.LockedUntil != nil && time.Now().Before(*a.LockedUntil) {
		return *a.LockedUntil, true
	}
	return time.Time{}, false
}
