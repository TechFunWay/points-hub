package pointshub

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"os"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/model"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"gorm.io/gorm"
)

// 登录图形验证码：4 位、PNG 出图、一次性消费。
//
// 为什么不用底座 core/captcha 的图：它的字形是固定 7×13 的 basicfont 放大两倍，
// 还叠三条随机干扰线与噪点；塞进登录框 120px 宽后 2/Z、5/S、8/B 很难分。
// 本应用只需要登录场景，自己画一张 120×45 的 PNG：字形放大 3 倍、干扰线只画在
// 文字下层、不加噪点；校验仍是「盐 + SHA-256、一次性、5 次尝试、5 分钟过期」。
// 必须输出位图而不是内嵌文字的 SVG——SVG 的文本节点会被前端直接读走，验证码就失效了。
const (
	captchaAlphabet = "34679ACDEFGHJKMNPQRTUVWXY" // 去掉 0/1/2/5/8/B/I/L/O/S/Z 等易混字符
	captchaLen      = 4
	captchaTTL      = 5 * time.Minute
	captchaMaxTries = 5
	captchaScene    = "login"
	captchaWidth    = 120
	captchaHeight   = 45
)

// LoginCaptcha 是登录验证码挑战：明文不落库，只存盐与哈希。
type LoginCaptcha struct {
	ID        uint       `gorm:"primarykey" json:"id"`
	Scene     string     `gorm:"size:32;index" json:"scene"`
	CodeHash  string     `gorm:"size:64;not null" json:"-"`
	Salt      string     `gorm:"size:32;not null" json:"-"`
	Attempts  int        `gorm:"not null;default:0" json:"-"`
	UsedAt    *time.Time `json:"-"`
	ExpiresAt time.Time  `gorm:"index;not null" json:"expires_at"`
	IP        string     `gorm:"size:60" json:"-"`
	CreatedAt time.Time  `json:"created_at"`
}

func (LoginCaptcha) TableName() string { return "pointshub_captchas" }

func init() {
	model.Register(model.Spec{Table: "pointshub_captchas", Owner: "app", Bundle: model.BundleAdvisory,
		Comment: "登录图形验证码挑战（一次性、只存哈希）"})
}

func hashCode(salt, code string) string {
	sum := sha256.Sum256([]byte(salt + ":" + code))
	return hex.EncodeToString(sum[:])
}

func randomFromAlphabet(n int) string {
	out := make([]byte, n)
	for i := range out {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(captchaAlphabet))))
		if err != nil {
			out[i] = captchaAlphabet[time.Now().Nanosecond()%len(captchaAlphabet)]
			continue
		}
		out[i] = captchaAlphabet[idx.Int64()]
	}
	return string(out)
}

func randomSalt() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// renderCaptchaPNG 画一张 120×45 的位图：小画布 40×15 上写字，再放大 3 倍。
// 不画横穿字符的干扰线、也不撒噪点——它们会补上字形缺口，把 C 看成 G、V 看成 Y。
// 可读性优先，防机器靠「一次性 + 5 次尝试 + 5 分钟过期」兜底。
func renderCaptchaPNG(code string) ([]byte, error) {
	smallW, smallH := captchaWidth/3, captchaHeight/3
	canvas := image.NewRGBA(image.Rect(0, 0, smallW, smallH))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{R: 244, G: 247, B: 255, A: 255}}, image.Point{}, draw.Src)

	inks := []color.RGBA{
		{R: 49, G: 46, B: 129, A: 255}, {R: 15, G: 118, B: 110, A: 255},
		{R: 146, G: 64, B: 14, A: 255}, {R: 30, G: 64, B: 175, A: 255},
	}
	for i, ch := range code {
		x := 2 + i*9
		// 轻微上下错位（0/1 像素），放大后仍清楚，但不像印刷体那样呆板。
		y := 12 + (i%2)*1
		drawer := &font.Drawer{
			Dst:  canvas,
			Src:  image.NewUniform(inks[i%len(inks)]),
			Face: basicfont.Face7x13,
			Dot:  fixed.P(x, y),
		}
		drawer.DrawString(string(ch))
	}

	result := image.NewRGBA(image.Rect(0, 0, captchaWidth, captchaHeight))
	xdraw.NearestNeighbor.Scale(result, result.Bounds(), canvas, canvas.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, result); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// handleCaptcha 下发图形验证码：GET /api/pointshub/captcha → {id, image, expires_in}。
func handleCaptcha(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		now := time.Now()
		// 顺手清掉一天前的过期挑战，表不会无限增长。
		db.Where("expires_at < ?", now.Add(-24*time.Hour)).Delete(&LoginCaptcha{})
		code := randomFromAlphabet(captchaLen)
		salt := randomSalt()
		pngBytes, err := renderCaptchaPNG(code)
		if err != nil {
			response.ErrorInternal(c, "验证码生成失败，请稍后重试")
			return
		}
		row := LoginCaptcha{
			Scene: captchaScene, CodeHash: hashCode(salt, code), Salt: salt,
			ExpiresAt: now.Add(captchaTTL), IP: c.ClientIP(),
		}
		if err := db.Create(&row).Error; err != nil {
			response.ErrorInternal(c, "验证码生成失败，请稍后重试")
			return
		}
		response.Success(c, gin.H{
			"id":         row.ID,
			"image":      "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
			"expires_in": int(captchaTTL.Seconds()),
		})
	}
}

// loginCaptchaRequired 读系统配置「登录需要验证码」（默认开启）。
// 关掉后 handleUnifiedLogin 与 handleMemberLogin 的全部表单入口都不再校验图形验证码，
// 但失败锁定（login_fail_threshold）、锁定时长（login_lock_minutes）与公开面限流照旧生效。
func loginCaptchaRequired(db *gorm.DB) bool {
	return sysBool(db, sysKeyLoginCaptcha, true)
}

// verifyCaptcha 校验图形验证码并返回给用户看的中文错误；空串表示通过。
// required=false 时允许完全不提交验证码（扫码令牌这类持有凭证入口）。
// 系统配置 login_captcha_required 关掉后一律直接放行，见 loginCaptchaRequired。
//
// POINTSHUB_DEV_NO_CAPTCHA=1 是本机自动化验收专用开关：只跳过校验，不下发答案，
// 生产部署绝不要设置；不设置时行为与正常校验完全一致。
func verifyCaptcha(db *gorm.DB, id uint, code string, required bool) string {
	if os.Getenv("POINTSHUB_DEV_NO_CAPTCHA") == "1" {
		return ""
	}
	// 系统配置关掉验证码时直接放行：登录页不再展示输入框，
	// 旧页面残留的 captcha_id 也一并忽略，避免关掉开关后把用户卡在登录页。
	if !loginCaptchaRequired(db) {
		return ""
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if id == 0 {
		if required {
			return "请先获取图形验证码"
		}
		return ""
	}
	if code == "" {
		return "请输入验证码"
	}
	var row LoginCaptcha
	if err := db.First(&row, id).Error; err != nil {
		return "验证码已过期，请换一张"
	}
	if row.UsedAt != nil {
		return "验证码已使用，请换一张"
	}
	if !row.ExpiresAt.After(time.Now()) {
		return "验证码已过期，请换一张"
	}
	if row.Attempts >= captchaMaxTries {
		return "验证码错误次数过多，请换一张"
	}
	if subtle.ConstantTimeCompare([]byte(hashCode(row.Salt, code)), []byte(row.CodeHash)) != 1 {
		db.Model(&LoginCaptcha{}).Where("id = ?", row.ID).UpdateColumn("attempts", gorm.Expr("attempts + 1"))
		return "验证码不正确"
	}
	now := time.Now()
	db.Model(&LoginCaptcha{}).Where("id = ? AND used_at IS NULL", row.ID).Update("used_at", &now)
	return ""
}
