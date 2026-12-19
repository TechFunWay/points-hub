package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func secTestRouter(db *gorm.DB) *gin.Engine {
	r := gin.New()
	r.GET("/profile", requireAdmin(db, ""), handleAdminProfile(db))
	r.PUT("/security", requireAdmin(db, ""), handleAdminSecurity(db))
	r.POST("/forgot/questions", handleForgotQuestions(db))
	r.POST("/forgot/reset", handleForgotReset(db))
	return r
}

func secReq(t *testing.T, r *gin.Engine, method, path, token, body string) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	out := map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func secQuestionsFrom(t *testing.T, d map[string]interface{}) []interface{} {
	t.Helper()
	qs, ok := d["security_questions"].([]interface{})
	if !ok {
		t.Fatalf("security_questions 不是数组: %v", d)
	}
	return qs
}

// TestSecurityQuestionsThreePairsAndRecovery 锁定三组自设问答 + 三组全对才可重置的契约。
func TestSecurityQuestionsThreePairsAndRecovery(t *testing.T) {
	db := newChannelTestDB(t)
	adminTok, _ := prefsTestTokens(t, db)
	r := secTestRouter(db)

	code, out := secReq(t, r, http.MethodGet, "/profile", adminTok, "")
	if code != http.StatusOK {
		t.Fatalf("profile code=%d %v", code, out)
	}
	prof := dataOf(t, out)
	if prof["has_security_question"] != false || prof["security_question_count"].(float64) != 0 {
		t.Fatalf("新账号应未设置安全问题: %v", prof)
	}
	if qs, _ := prof["security_questions"].([]interface{}); len(qs) != 0 {
		t.Fatalf("新账号 security_questions 应为空数组: %v", prof["security_questions"])
	}

	// 少于三组 / 空答案 / 重复问题都要 400
	bad := []string{
		`{"security_questions":[{"question":"母亲的姓名","answer":"aaa"}]}`,
		`{"security_questions":[{"question":"母亲的姓名","answer":""},{"question":"城市","answer":"bbb"},{"question":"学校","answer":"ccc"}]}`,
		`{"security_questions":[{"question":"母亲的姓名","answer":"aaa"},{"question":"母亲的姓名","answer":"bbb"},{"question":"学校","answer":"ccc"}]}`,
		`{"security_questions":[{"question":"母亲的姓名","answer":"a"},{"question":"城市","answer":"bbb"},{"question":"学校","answer":"ccc"}]}`,
	}
	for i, b := range bad {
		if c, _ := secReq(t, r, http.MethodPut, "/security", adminTok, b); c != http.StatusBadRequest {
			t.Fatalf("非法输入 %d 应 400，得到 %d", i, c)
		}
	}

	good := `{"security_questions":[{"question":"母亲的姓名","answer":"ZhangMi"},{"question":"出生的城市","answer":"Wuhan"},{"question":"第一份工作","answer":"Teacher"}]}`
	code, out = secReq(t, r, http.MethodPut, "/security", adminTok, good)
	if code != http.StatusOK {
		t.Fatalf("保存三组安全问题失败: %d %v", code, out)
	}
	sd := dataOf(t, out)
	if sd["security_question_count"].(float64) != 3 || len(secQuestionsFrom(t, sd)) != 3 {
		t.Fatalf("保存后应返回三组问题: %v", sd)
	}

	var sq database.SecurityQuestion
	if err := db.Where("user_id = ?", 1).First(&sq).Error; err != nil {
		t.Fatalf("读取安全问题行: %v", err)
	}
	if sq.Question3 != "第一份工作" || sq.Answer3 == "" || strings.Contains(sq.Answer3, "Teacher") {
		t.Fatalf("第三组未落库或答案未哈希: %+v", sq)
	}
	if !auth.VerifyPassword(sq.Answer1, "zhangmi") {
		t.Fatal("答案应按旧版口径小写哈希存储")
	}

	code, out = secReq(t, r, http.MethodGet, "/profile", adminTok, "")
	prof = dataOf(t, out)
	if prof["has_security_question"] != true || prof["security_question_count"].(float64) != 3 {
		t.Fatalf("profile 未回显三组: %v", prof)
	}
	if got := secQuestionsFrom(t, prof); len(got) != 3 || got[0] != "母亲的姓名" || got[2] != "第一份工作" {
		t.Fatalf("profile.security_questions 顺序不对: %v", got)
	}

	// 找回第 1 步：按账号拿问题文本（不带答案）
	code, out = secReq(t, r, http.MethodPost, "/forgot/questions", "", `{"account":"boss"}`)
	if code != http.StatusOK {
		t.Fatalf("forgot/questions code=%d %v", code, out)
	}
	fq := dataOf(t, out)
	if fq["has_questions"] != true || len(fq["questions"].([]interface{})) != 3 {
		t.Fatalf("应返回三组问题: %v", fq)
	}
	b, _ := json.Marshal(fq)
	if strings.Contains(string(b), "zhangmi") || strings.Contains(string(b), "answer") {
		t.Fatalf("问题接口不得泄露答案: %s", b)
	}
	// 未知账号与未设置账号结果一致（has_questions=false）
	code, out = secReq(t, r, http.MethodPost, "/forgot/questions", "", `{"account":"ghost-user"}`)
	if code != http.StatusOK || dataOf(t, out)["has_questions"] != false {
		t.Fatalf("未知账号应 same-shape has_questions=false: %d %v", code, out)
	}

	// 三组错一组（第三组错）都不能重置
	code, out = secReq(t, r, http.MethodPost, "/forgot/reset", "", `{"account":"boss","answers":["zhangmi","wuhan","WRONG"],"new_password":"NewPass123"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("错一组应 400，得到 %d %v", code, out)
	}
	var u database.User
	_ = db.First(&u, 1).Error
	if auth.VerifyPassword(u.Password, "NewPass123") {
		t.Fatal("错误答案不得改密码")
	}

	// 三组全对（大小写不敏感）→ 重置成功，旧密码失效，AuthVersion 递增
	code, out = secReq(t, r, http.MethodPost, "/forgot/reset", "", `{"account":"boss","answers":["ZHANGMI","wuhan","teacher"],"new_password":"NewPass123"}`)
	if code != http.StatusOK {
		t.Fatalf("三组全对应允许重置: %d %v", code, out)
	}
	_ = db.First(&u, 1).Error
	if !auth.VerifyPassword(u.Password, "NewPass123") {
		t.Fatal("新密码未生效")
	}
	if u.AuthVersion != 2 {
		t.Fatalf("重置后 AuthVersion 应递增，得到 %d", u.AuthVersion)
	}
	// 旧管理员令牌应失效（auth_version 变了）
	if c, _ := secReq(t, r, http.MethodGet, "/profile", adminTok, ""); c != http.StatusUnauthorized {
		t.Fatalf("重置后旧令牌应 401，得到 %d", c)
	}

	// 新密码可登录（走统一登录的密码校验路径）
	if _, err := auth.GenerateTokenWithTTL(u.ID, u.Username, u.Role, u.AuthVersion, jwtSecretOf(db), time.Hour); err != nil {
		t.Fatalf("新密码账号可签发令牌: %v", err)
	}
}

// TestSecurityQuestionsLegacyOnePair 旧版只设置过一组（Question1/Answer1）的账号仍可按 1 组找回。
func TestSecurityQuestionsLegacyOnePair(t *testing.T) {
	db := newChannelTestDB(t)
	h, _ := auth.HashPassword("oldanswer")
	if err := db.Create(&database.SecurityQuestion{UserID: 1, Question1: "旧问题", Answer1: h}).Error; err != nil {
		t.Fatalf("seed legacy: %v", err)
	}
	r := secTestRouter(db)
	code, out := secReq(t, r, http.MethodPost, "/forgot/questions", "", `{"account":"boss"}`)
	if code != http.StatusOK {
		t.Fatalf("legacy questions code=%d", code)
	}
	fq := dataOf(t, out)
	if len(fq["questions"].([]interface{})) != 1 || fq["questions"].([]interface{})[0] != "旧问题" {
		t.Fatalf("legacy 应返回 1 组问题: %v", fq)
	}
	code, out = secReq(t, r, http.MethodPost, "/forgot/reset", "", `{"account":"boss","answers":["oldanswer"],"new_password":"NewPass456"}`)
	if code != http.StatusOK {
		t.Fatalf("legacy 一组答案应可找回: %d %v", code, out)
	}
}

// TestSecurityQuestionsAttemptLock 错答案累计到阈值后锁定（与登录同一套 CredentialAttempt）。
func TestSecurityQuestionsAttemptLock(t *testing.T) {
	db := newChannelTestDB(t)
	adminTok, _ := prefsTestTokens(t, db)
	r := secTestRouter(db)
	good := `{"security_questions":[{"question":"q1","answer":"a111"},{"question":"q2","answer":"b222"},{"question":"q3","answer":"c333"}]}`
	if c, _ := secReq(t, r, http.MethodPut, "/security", adminTok, good); c != http.StatusOK {
		t.Fatalf("setup code=%d", c)
	}
	bad := `{"account":"boss","answers":["x","y","z"],"new_password":"NewPass789"}`
	var last int
	for i := 0; i < 5; i++ {
		last, _ = secReq(t, r, http.MethodPost, "/forgot/reset", "", bad)
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("连续 5 次错答案应 429，最后得到 %d", last)
	}
	// 锁定期间即使答案正确也拒绝
	ok := `{"account":"boss","answers":["a111","b222","c333"],"new_password":"NewPass789"}`
	if c, _ := secReq(t, r, http.MethodPost, "/forgot/reset", "", ok); c != http.StatusTooManyRequests {
		t.Fatalf("锁定期间应 429，得到 %d", c)
	}
}
