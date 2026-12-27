package pointshub

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// findMember 按路径 id 查成员；不存在直接写回 404。
func findMember(db *gorm.DB, c *gin.Context) (*Member, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.ErrorBadRequest(c, "成员编号无效")
		return nil, false
	}
	var m Member
	if err := db.First(&m, id).Error; err != nil {
		response.ErrorNotFound(c, "成员不存在")
		return nil, false
	}
	return &m, true
}

// importRows 解析 CSV（列：编号,姓名,部门，可带表头），逐行校验：
// 编号姓名必填、文件内不重复、库内已存在跳过不覆盖；合法行单事务写入，逐行返回失败原因。
func importRows(db *gorm.DB, c *gin.Context, r io.Reader) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	type failRow struct {
		Line   int    `json:"line"`
		Code   string `json:"code"`
		Reason string `json:"reason"`
	}
	// 先读表头，按列名定位「编号/姓名/部门」（2026-12-11 用户要求：列顺序随意）。
	header, herr := cr.Read()
	if herr == io.EOF {
		response.ErrorBadRequest(c, "文件是空的：第一行需要是表头（编号,姓名,部门）")
		return
	}
	if herr != nil {
		response.ErrorBadRequest(c, "CSV 解析失败，请确认是逗号分隔的 CSV")
		return
	}
	for i := range header {
		header[i] = strings.TrimSpace(strings.TrimPrefix(header[i], "\ufeff"))
	}
	colIdx := memberColumnIndex(header)
	if err := validateMemberHeader(colIdx, header); err != nil {
		response.ErrorBadRequest(c, err.Error())
		return
	}

	var okCount, failed int
	fails := []failRow{}
	seen := map[string]bool{}
	pending := []Member{}
	lineNo := 0
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		lineNo++
		if err != nil {
			fails = append(fails, failRow{Line: lineNo, Reason: "CSV 行格式错误"})
			failed++
			continue
		}
		for i := range rec {
			rec[i] = strings.TrimSpace(strings.TrimPrefix(rec[i], "\ufeff"))
		}
		code := cellAt(rec, colIdx, "编号")
		name := cellAt(rec, colIdx, "姓名")
		if code == "" && name == "" {
			continue // 空行
		}
		if code == "" || name == "" {
			fails = append(fails, failRow{Line: lineNo, Reason: "编号与姓名不能为空"})
			failed++
			continue
		}
		if len(code) > 64 || len(name) > 64 {
			fails = append(fails, failRow{Line: lineNo, Code: code, Reason: "超过 64 字符"})
			failed++
			continue
		}
		if seen[code] {
			fails = append(fails, failRow{Line: lineNo, Code: code, Reason: "文件内编号重复"})
			failed++
			continue
		}
		var cnt int64
		db.Model(&Member{}).Where("code = ?", code).Count(&cnt)
		if cnt > 0 {
			fails = append(fails, failRow{Line: lineNo, Code: code, Reason: "编号已存在，跳过不覆盖"})
			failed++
			continue
		}
		seen[code] = true
		g := cellAt(rec, colIdx, "部门")
		pending = append(pending, Member{Code: code, Name: name, GroupName: g, Status: "active"})
		okCount++
	}
	if len(pending) > 0 {
		err := db.Transaction(func(tx *gorm.DB) error {
			for i := range pending {
				pending[i].Credential = newCredential(tx)
				pending[i].PersonalToken = newPersonalToken(tx)
				if err := tx.Create(&pending[i]).Error; err != nil {
					return fmt.Errorf("写入 %s 失败: %w", pending[i].Code, err)
				}
			}
			return nil
		})
		if err != nil {
			response.ErrorInternal(c, "导入失败")
			return
		}
	}
	if okCount > 0 || failed > 0 {
		audit.Log(db, c, "pointshub_member_import", "member", 0,
			fmt.Sprintf("导入成员：成功 %d 人，失败/跳过 %d 人", okCount, failed))
	}
	// 前端「导入结果」弹窗读 errors[].{line,message}；failures 是早期字段，保留兼容。
	errItems := make([]gin.H, 0, len(fails))
	for _, f := range fails {
		msg := f.Reason
		if f.Code != "" {
			msg = f.Code + "：" + f.Reason
		}
		errItems = append(errItems, gin.H{"line": f.Line, "message": msg})
	}
	response.Success(c, gin.H{"success": okCount, "failed": failed, "errors": errItems, "failures": fails})
}
