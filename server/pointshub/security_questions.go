package pointshub

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 安全问题：每个管理员账号设置三组「自设问题 + 答案」，忘记密码时三组答案全部答对才能重置。
// 旧版只用 Question1/Answer1 存过一组：读取时按「完整组数」兼容（1 组也能走找回），
// 登录后个人中心会提示补全三组。

const securityQuestionCount = 3

type securityQuestionInput struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// securityQuestionStored 是一组已存的安全问题（问题文本 + 答案的 bcrypt 哈希）。
type securityQuestionStored struct {
	Question string
	Hash     string
}

// adminSecurityQuestionPairs 返回该账号已完整设置的安全问题，按 1→3 顺序。
// 只有「问题非空且答案哈希非空」才算一组，避免旧脏数据被误当成已设置。
func adminSecurityQuestionPairs(db *gorm.DB, userID uint) []securityQuestionStored {
	out := make([]securityQuestionStored, 0, securityQuestionCount)
	var sq database.SecurityQuestion
	if err := db.Where("user_id = ?", userID).First(&sq).Error; err != nil {
		return out
	}
	qs := [securityQuestionCount]string{sq.Question1, sq.Question2, sq.Question3}
	hs := [securityQuestionCount]string{sq.Answer1, sq.Answer2, sq.Answer3}
	for i := 0; i < securityQuestionCount; i++ {
		if strings.TrimSpace(qs[i]) != "" && strings.TrimSpace(hs[i]) != "" {
			out = append(out, securityQuestionStored{Question: strings.TrimSpace(qs[i]), Hash: hs[i]})
		}
	}
	return out
}

// adminSecurityQuestionTexts 只取问题文本（供个人中心回显 / 找回密码展示，绝不带答案哈希）。
func adminSecurityQuestionTexts(db *gorm.DB, userID uint) []string {
	pairs := adminSecurityQuestionPairs(db, userID)
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p.Question)
	}
	return out
}

// normalizeSecurityQuestions 校验三组自设问答：必须三组、逐组非空、问题不重复、
// 答案至少 2 个字符且不超过 bcrypt 的 72 字节上限。返回给用户看的中文错误（空串=通过）。
func normalizeSecurityQuestions(in []securityQuestionInput) ([]securityQuestionInput, string) {
	if len(in) != securityQuestionCount {
		return nil, fmt.Sprintf("请设置 %d 组安全问题", securityQuestionCount)
	}
	out := make([]securityQuestionInput, securityQuestionCount)
	seen := make(map[string]bool, securityQuestionCount)
	for i := range in {
		q := strings.TrimSpace(in[i].Question)
		a := strings.TrimSpace(in[i].Answer)
		if q == "" || a == "" {
			return nil, fmt.Sprintf("请填写第 %d 组安全问题和答案", i+1)
		}
		if utf8.RuneCountInString(q) > 200 {
			return nil, fmt.Sprintf("第 %d 组安全问题不能超过 200 个字", i+1)
		}
		if utf8.RuneCountInString(a) < 2 {
			return nil, fmt.Sprintf("第 %d 组答案至少 2 个字符", i+1)
		}
		if len(a) > 72 {
			return nil, fmt.Sprintf("第 %d 组答案不能超过 72 个字节", i+1)
		}
		key := strings.ToLower(q)
		if seen[key] {
			return nil, "三组安全问题不能重复"
		}
		seen[key] = true
		out[i] = securityQuestionInput{Question: q, Answer: a}
	}
	return out, ""
}

// hashSecurityAnswer 与旧版存储口径一致：去首尾空格、转小写后 bcrypt。
func hashSecurityAnswer(answer string) (string, error) {
	return auth.HashPassword(strings.ToLower(strings.TrimSpace(answer)))
}

// saveAdminSecurityQuestions 三组整体替换：旧版只写 Question1/Answer1 的账号补全后写满 6 个字段。
func saveAdminSecurityQuestions(db *gorm.DB, userID uint, pairs []securityQuestionInput) error {
	hashes := make([]string, securityQuestionCount)
	for i, p := range pairs {
		h, err := hashSecurityAnswer(p.Answer)
		if err != nil {
			return err
		}
		hashes[i] = h
	}
	var sq database.SecurityQuestion
	err := db.Where("user_id = ?", userID).First(&sq).Error
	if err == gorm.ErrRecordNotFound {
		return db.Create(&database.SecurityQuestion{
			UserID:    userID,
			Question1: pairs[0].Question, Answer1: hashes[0],
			Question2: pairs[1].Question, Answer2: hashes[1],
			Question3: pairs[2].Question, Answer3: hashes[2],
		}).Error
	}
	if err != nil {
		return err
	}
	return db.Model(&sq).Updates(map[string]interface{}{
		"question1": pairs[0].Question, "answer1": hashes[0],
		"question2": pairs[1].Question, "answer2": hashes[1],
		"question3": pairs[2].Question, "answer3": hashes[2],
	}).Error
}

// handleAdminSecurity 保存三组自设安全问题（PUT /pointshub/admin/profile/security）。
// 请求体：{"security_questions":[{"question":"…","answer":"…"} × 3]}。
func handleAdminSecurity(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _, ok := currentAdmin(c, db)
		if !ok {
			return
		}
		var req struct {
			SecurityQuestions []securityQuestionInput `json:"security_questions"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		pairs, msg := normalizeSecurityQuestions(req.SecurityQuestions)
		if msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		if err := saveAdminSecurityQuestions(db, u.ID, pairs); err != nil {
			response.ErrorInternal(c, "保存失败，请重试")
			return
		}
		questions := make([]string, 0, securityQuestionCount)
		for _, p := range pairs {
			questions = append(questions, p.Question)
		}
		response.Success(c, gin.H{
			"ok": true, "security_questions": questions, "security_question_count": len(questions),
			"has_security_question": true, "security_question": questions[0],
		})
	}
}

// handleForgotQuestions 找回密码第 1 步：按登录账号（账号/邮箱/手机号）返回三组安全问题文本。
// 账号不存在与未设置安全问题返回同一种空结果，不暴露账号是否存在。
func handleForgotQuestions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Account string `json:"account"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Account) == "" {
			response.ErrorBadRequest(c, "请输入账号")
			return
		}
		questions := []string{}
		if u, err := database.FindUserByLogin(db, strings.TrimSpace(req.Account)); err == nil && u.Status == 1 {
			questions = adminSecurityQuestionTexts(db, u.ID)
		}
		response.Success(c, gin.H{"has_questions": len(questions) > 0, "questions": questions})
	}
}

// handleForgotReset 找回密码第 2 步：三组答案全部答对才把管理员密码重置为新密码。
// 失败计入 CredentialAttempt 失败锁定（与登录同一套阈值），成功清空。
func handleForgotReset(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Account     string   `json:"account"`
			Answers     []string `json:"answers"`
			NewPassword string   `json:"new_password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		account := strings.TrimSpace(req.Account)
		if account == "" {
			response.ErrorBadRequest(c, "请输入账号")
			return
		}
		key := attemptKey(c, "forgot|"+account)
		if until, locked := lockedUntil(db, key); locked {
			minutes := int(until.Sub(nowUTC()).Minutes()) + 1
			response.Error(c, 429, CodeMemberLocked, "失败次数过多，请 "+itoa(minutes)+" 分钟后再试")
			return
		}
		min := sysInt(db, "admin_password_min_length", 6)
		if min < 6 {
			min = 6
		}
		if !validPassword(req.NewPassword, min) {
			response.ErrorBadRequest(c, "新密码至少 "+itoa(min)+" 位")
			return
		}
		u, uerr := database.FindUserByLogin(db, account)
		if uerr != nil || u.Status != 1 {
			if locked, minutes := noteFail(db, key); locked {
				response.Error(c, 429, CodeMemberLocked, "失败次数过多，已锁定 "+itoa(minutes)+" 分钟")
				return
			}
			response.ErrorBadRequest(c, "安全问题答案不正确")
			return
		}
		pairs := adminSecurityQuestionPairs(db, u.ID)
		if len(pairs) == 0 {
			if locked, minutes := noteFail(db, key); locked {
				response.Error(c, 429, CodeMemberLocked, "失败次数过多，已锁定 "+itoa(minutes)+" 分钟")
				return
			}
			response.ErrorBadRequest(c, "安全问题答案不正确")
			return
		}
		if len(req.Answers) != len(pairs) {
			response.ErrorBadRequest(c, "请填写所有安全问题的答案")
			return
		}
		ok := true
		for i := range pairs {
			ans := strings.TrimSpace(req.Answers[i])
			if ans == "" {
				response.ErrorBadRequest(c, "请填写所有安全问题的答案")
				return
			}
			if !auth.VerifyPassword(pairs[i].Hash, strings.ToLower(ans)) {
				ok = false
			}
		}
		if !ok {
			if locked, minutes := noteFail(db, key); locked {
				response.Error(c, 429, CodeMemberLocked, "失败次数过多，已锁定 "+itoa(minutes)+" 分钟")
				return
			}
			response.ErrorBadRequest(c, "安全问题答案不正确")
			return
		}
		if err := userResetPassword(db, u.ID, req.NewPassword); err != nil {
			response.ErrorInternal(c, "重置失败，请稍后重试")
			return
		}
		clearFails(db, key)
		response.Success(c, gin.H{"ok": true})
	}
}
