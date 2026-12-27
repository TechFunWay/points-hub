package pointshub

import (
	"errors"
	"github.com/TechFunWay/fungo/core/audit"
	"strings"

	"github.com/TechFunWay/fungo/core/auth"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---- 成员管理（FR-001/002/020）----

type memberReq struct {
	Code      string `json:"code"`
	Account   string `json:"account"`
	Name      string `json:"name"`
	GroupName string `json:"group_name"`
	Password  string `json:"password"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

func handleListMembers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size := utils.NormalizePage(utils.Atoi(c.Query("page"), 1), utils.Atoi(c.Query("size"), 20))
		q := db.Model(&Member{})
		if kw := strings.TrimSpace(c.Query("q")); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("code LIKE ? OR account LIKE ? OR name LIKE ? OR group_name LIKE ?", like, like, like, like)
		}
		if st := c.Query("status"); st == "active" || st == "disabled" {
			q = q.Where("status = ?", st)
		}
		if c.Query("negative") == "1" {
			// 成员表的列是 id；子查询按流水聚合出负分成员。
			q = q.Where("id IN (SELECT member_id FROM pointshub_ledger WHERE deleted_at IS NULL GROUP BY member_id HAVING COALESCE(SUM(delta),0) < 0)")
		}
		var total int64
		q.Count(&total)
		var rows []Member
		q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
		items := make([]gin.H, 0, len(rows))
		for i := range rows {
			items = append(items, memberView(&rows[i], balanceOf(db, rows[i].ID)))
		}
		response.SuccessPage(c, items, total, page, size)
	}
}

func handleCreateMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req memberReq
		if err := c.ShouldBindJSON(&req); err != nil || req.Code == "" || req.Name == "" {
			response.ErrorBadRequest(c, "编号与姓名不能为空")
			return
		}
		var cnt int64
		db.Model(&Member{}).Where("code = ?", strings.TrimSpace(req.Code)).Count(&cnt)
		if cnt > 0 {
			response.ErrorBadRequest(c, "编号已存在，不会覆盖")
			return
		}
		account := strings.TrimSpace(req.Account)
		if account != "" {
			var acnt int64
			db.Model(&Member{}).Where("LOWER(account) = LOWER(?)", account).Count(&acnt)
			if acnt > 0 {
				response.ErrorBadRequest(c, "账号已存在，不会覆盖")
				return
			}
		}
		hash := ""
		if pw := req.Password; pw != "" {
			if msg := validateMemberPassword(db, pw); msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			h, err := auth.HashPassword(pw)
			if err != nil {
				response.ErrorInternal(c, "密码保存失败")
				return
			}
			hash = h
		}
		emailPtr, phonePtr, msg := normalizeMemberContact(req.Email, req.Phone)
		if msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		if msg := ensureMemberContactFree(db, 0, emailPtr, phonePtr); msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		m := Member{Code: strings.TrimSpace(req.Code), Account: account, Name: strings.TrimSpace(req.Name), GroupName: strings.TrimSpace(req.GroupName), Status: "active", Credential: newCredential(db), PersonalToken: newPersonalToken(db), PasswordHash: hash, Email: emailPtr, Phone: phonePtr}
		if err := db.Create(&m).Error; err != nil {
			response.ErrorInternal(c, "新增失败，请重试")
			return
		}
		resp := memberView(&m, 0)
		resp["credential"] = m.Credential
		resp["personal_token"] = m.PersonalToken
		resp["url"] = publicBaseURL(c) + "/#/s/" + m.PersonalToken
		audit.Log(db, c, "pointshub_member_create", "member", m.ID, "新增成员 "+memberAuditLabel(&m))
		response.Success(c, resp)
	}
}

func handleUpdateMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		var req struct {
			Code      *string `json:"code"`
			Account   *string `json:"account"`
			Name      *string `json:"name"`
			GroupName *string `json:"group_name"`
			Status    *string `json:"status"`
			Password  *string `json:"password"`
			Email     *string `json:"email"`
			Phone     *string `json:"phone"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		upd := map[string]interface{}{}
		changed := []string{}
		if req.Code != nil && strings.TrimSpace(*req.Code) != "" && strings.TrimSpace(*req.Code) != m.Code {
			code := strings.TrimSpace(*req.Code)
			var cnt int64
			db.Model(&Member{}).Where("code = ? AND id <> ?", code, m.ID).Count(&cnt)
			if cnt > 0 {
				response.ErrorBadRequest(c, "编号已存在，不会覆盖")
				return
			}
			upd["code"] = code
			changed = append(changed, "编号")
		}
		if req.Account != nil {
			account := strings.TrimSpace(*req.Account)
			if account != "" {
				var cnt int64
				db.Model(&Member{}).Where("LOWER(account) = LOWER(?) AND id <> ?", account, m.ID).Count(&cnt)
				if cnt > 0 {
					response.ErrorBadRequest(c, "账号已存在，不会覆盖")
					return
				}
			}
			upd["account"] = account
			changed = append(changed, "登录账号")
		}
		if req.Password != nil && *req.Password != "" {
			if msg := validateMemberPassword(db, *req.Password); msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			h, err := auth.HashPassword(*req.Password)
			if err != nil {
				response.ErrorInternal(c, "密码保存失败")
				return
			}
			upd["password_hash"] = h
			changed = append(changed, "登录密码")
		}
		if req.Email != nil || req.Phone != nil {
			email, phone := "", ""
			if req.Email != nil {
				email = *req.Email
			}
			if req.Phone != nil {
				phone = *req.Phone
			}
			emailPtr, phonePtr, msg := normalizeMemberContact(email, phone)
			if msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			if msg := ensureMemberContactFree(db, m.ID, emailPtr, phonePtr); msg != "" {
				response.ErrorBadRequest(c, msg)
				return
			}
			upd["email"] = nil
			upd["phone"] = nil
			changed = append(changed, "联系方式")
			if emailPtr != nil {
				upd["email"] = *emailPtr
			}
			if phonePtr != nil {
				upd["phone"] = *phonePtr
			}
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
			upd["name"] = strings.TrimSpace(*req.Name)
			changed = append(changed, "姓名")
		}
		if req.GroupName != nil {
			upd["group_name"] = strings.TrimSpace(*req.GroupName)
			changed = append(changed, "部门")
		}
		if req.Status != nil && (*req.Status == "active" || *req.Status == "disabled") {
			upd["status"] = *req.Status
			changed = append(changed, "状态")
		}
		if len(upd) > 0 {
			if err := db.Model(m).Updates(upd).Error; err != nil {
				response.ErrorInternal(c, "更新失败")
				return
			}
		}
		db.First(m, m.ID)
		if len(upd) > 0 {
			audit.Log(db, c, "pointshub_member_update", "member", m.ID,
				"修改成员 "+memberAuditLabel(m)+"："+strings.Join(changed, "、"))
		}
		response.Success(c, memberView(m, balanceOf(db, m.ID)))
	}
}

var errMemberHasPendingRedemption = errors.New("member has pending redemption")

// handleDeleteMember 删除成员：账号与凭证随成员记录一并移除；积分流水软删除并退出统计，
// 历史兑换单与礼品出入库明细保留快照作存档。存在待审核兑换申请时先拦截，避免兑换单悬空。
func handleDeleteMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		var pending int64
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&Redemption{}).Where("member_id = ? AND status = ?", m.ID, "pending").Count(&pending).Error; err != nil {
				return err
			}
			if pending > 0 {
				return errMemberHasPendingRedemption
			}
			if err := tx.Where("member_id = ?", m.ID).Delete(&Ledger{}).Error; err != nil {
				return err
			}
			if err := tx.Where("scope = ? AND principal_id = ?", "member", m.ID).Delete(&UserPref{}).Error; err != nil {
				return err
			}
			return tx.Delete(&Member{}, m.ID).Error
		})
		if err != nil {
			if errors.Is(err, errMemberHasPendingRedemption) {
				response.ErrorBadRequest(c, "该成员还有 "+itoa(int(pending))+" 条待审核的兑换申请，请先到「兑换审核」处理后再删除")
				return
			}
			response.ErrorInternal(c, "删除失败，请重试")
			return
		}
		audit.Log(db, c, "pointshub_member_delete", "member", m.ID,
			"删除成员 "+memberAuditLabel(m)+"，同时清理其积分流水与个人偏好")
		response.Success(c, gin.H{"ok": true})
	}
}

func handleResetCredential(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		m.Credential = newCredential(db)
		m.PersonalToken = newPersonalToken(db)
		if err := db.Model(m).Select("credential", "personal_token").Updates(m).Error; err != nil {
			response.ErrorInternal(c, "重置失败")
			return
		}
		audit.Log(db, c, "pointshub_member_reset_credential", "member", m.ID,
			"重置成员 "+memberAuditLabel(m)+" 的查询码与个人二维码")
		response.Success(c, gin.H{"credential": m.Credential, "personal_token": m.PersonalToken, "url": publicBaseURL(c) + "/#/s/" + m.PersonalToken})
	}
}

// validateMemberPassword 校验成员密码长度：使用业务配置 password_min_length，默认 8。
func validateMemberPassword(db *gorm.DB, pw string) string {
	minLen := businessconfig.Int(db, "password_min_length")
	if minLen < 6 {
		minLen = 8
	}
	if len(pw) < minLen {
		return "密码至少 " + itoa(minLen) + " 位"
	}
	return ""
}

func handleSetPassword(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		m, ok := findMember(db, c)
		if !ok {
			return
		}
		var req struct {
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ErrorBadRequest(c, "请求参数无效")
			return
		}
		if msg := validateMemberPassword(db, req.Password); msg != "" {
			response.ErrorBadRequest(c, msg)
			return
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			response.ErrorInternal(c, "设置失败")
			return
		}
		if err := db.Model(m).Update("password_hash", hash).Error; err != nil {
			response.ErrorInternal(c, "设置失败")
			return
		}
		audit.Log(db, c, "pointshub_member_set_password", "member", m.ID,
			"重置成员 "+memberAuditLabel(m)+" 的登录密码")
		response.Success(c, gin.H{"ok": true})
	}
}

// handleImportMembers CSV 批量导入（Excel 兼容，UTF-8 带 BOM）；列：编号,姓名,部门。
// 工号重复跳过不覆盖；逐行返回失败原因；全部合法才单事务写入。
func handleImportMembers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("file")
		if err != nil {
			response.ErrorBadRequest(c, "请上传 CSV 文件（列：编号,姓名,部门）")
			return
		}
		if file.Size > 2<<20 {
			response.ErrorBadRequest(c, "文件超过 2MB")
			return
		}
		f, err := file.Open()
		if err != nil {
			response.ErrorInternal(c, "读取文件失败")
			return
		}
		defer f.Close()
		importRows(db, c, f)
	}
}
