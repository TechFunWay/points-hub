package pointshub

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/businessconfig"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 积分流水 CSV 导入：列「编号,类型,分值,分类,事由,标签,时间」。
// 类型支持 奖励加分/处罚扣分/奖励/处罚/加/扣/+/−；分值也可写成 -5 表示扣分。
// 逐行校验、能写入的行一次事务落库，失败行返回原因（与成员导入同一交互口径）。
// 余额不足是否拒绝遵循 allow_negative：关闭时按文件顺序模拟余额，避免同批多行叠加后透支。

type ledgerImportRow struct {
	Line       int
	MemberID   uint
	Delta      int
	Category   string
	Reason     string
	Tags       []string
	OccurredAt time.Time
}

type ledgerImportFail struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func handleImportLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("file")
		if err != nil {
			response.ErrorBadRequest(c, "请上传 CSV 文件（列：编号,类型,分值,分类,备注,标签）")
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
		importLedgerRows(db, c, f)
	}
}

func importLedgerRows(db *gorm.DB, c *gin.Context, r io.Reader) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	records, err := cr.ReadAll()
	if err != nil {
		response.ErrorBadRequest(c, "CSV 解析失败，请确认是逗号分隔的 CSV")
		return
	}
	if len(records) == 0 {
		response.ErrorBadRequest(c, "文件是空的")
		return
	}
	for i := range records {
		for j := range records[i] {
			records[i][j] = strings.TrimSpace(strings.TrimPrefix(records[i][j], "\ufeff"))
		}
	}

	header := records[0]
	idx := ledgerColumnIndex(header)
	start := 1
	if idx.code < 0 && idx.typeCol < 0 {
		// 没有表头时按默认列序：编号,类型,分值,分类,事由,标签,时间
		idx = ledgerCols{code: 0, typeCol: 1, amount: 2, category: 3, reason: 4, tags: 5, occurred: 6}
		start = 0
	}
	if idx.code < 0 || idx.typeCol < 0 || idx.amount < 0 {
		response.ErrorBadRequest(c, "表头至少需要「编号、类型、分值」三列")
		return
	}

	var members []Member
	db.Where("status = ?", "active").Find(&members)
	byCode := map[string]*Member{}
	byName := map[string][]*Member{}
	for i := range members {
		byCode[members[i].Code] = &members[i]
		byName[members[i].Name] = append(byName[members[i].Name], &members[i])
	}

	allowNegative := businessconfig.Bool(db, "allow_negative")
	balances := map[uint]int{}

	pendings := make([]ledgerImportRow, 0, len(records))
	fails := make([]ledgerImportFail, 0)
	addFail := func(line int, msg string) {
		if len(fails) < 200 {
			fails = append(fails, ledgerImportFail{Line: line, Message: msg})
		}
	}

	for i := start; i < len(records); i++ {
		rec := records[i]
		line := i + 1
		code := ledgerCell(rec, idx.code, "编号")
		name := ledgerCell(rec, idx.name, "姓名")
		typeText := ledgerCell(rec, idx.typeCol, "类型")
		amountText := ledgerCell(rec, idx.amount, "分值")
		if code == "" && name == "" && typeText == "" && amountText == "" {
			continue // 空行
		}
		var m *Member
		if code != "" {
			m = byCode[code]
		} else if name != "" {
			if list := byName[name]; len(list) == 1 {
				m = list[0]
			} else if len(list) > 1 {
				addFail(line, "姓名 "+name+" 对应多个成员，请改填编号")
				continue
			}
		}
		if m == nil {
			addFail(line, "成员编号不存在或已停用")
			continue
		}

		amount := 0
		negativeSign := false
		raw := strings.ReplaceAll(amountText, "−", "-")
		if strings.HasPrefix(raw, "-") {
			negativeSign = true
			raw = strings.TrimPrefix(raw, "-")
		}
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			amount = n
		}
		if amount < 1 || amount > 100000 {
			addFail(line, "分值需为 1-100000 的正整数")
			continue
		}

		reward, ok := parseLedgerDirection(typeText)
		if !ok {
			addFail(line, "类型需填 奖励加分 / 处罚扣分（或 加 / 扣）")
			continue
		}
		if negativeSign {
			reward = false
		}
		delta := amount
		if !reward {
			delta = -amount
		}

		if delta < 0 && !allowNegative {
			balance, hit := balances[m.ID]
			if !hit {
				balance = balanceOf(db, m.ID)
			}
			if balance+delta < 0 {
				addFail(line, "余额不足（当前 "+strconv.Itoa(balance)+" 分），且当前配置不允许扣成负分")
				continue
			}
			balances[m.ID] = balance + delta
		} else if delta > 0 && !allowNegative {
			balance, hit := balances[m.ID]
			if !hit {
				balance = balanceOf(db, m.ID)
			}
			balances[m.ID] = balance + delta
		}

		category := ledgerCell(rec, idx.category, "分类")
		if category == "" {
			category = "奖励加分"
			if !reward {
				category = "处罚扣分"
			}
		}
		occurred := time.Now()
		if rawTime := ledgerCell(rec, idx.occurred, "时间"); rawTime != "" {
			if t, ok := parseLedgerTime(rawTime); ok {
				occurred = t
			} else {
				addFail(line, "时间格式无法识别，请用 2026-12-13 09:30 或 2026-12-13")
				continue
			}
		}

		pendings = append(pendings, ledgerImportRow{
			Line: line, MemberID: m.ID, Delta: delta, Category: category,
			Reason: ledgerCell(rec, idx.reason, "事由"), Tags: splitTags(ledgerCell(rec, idx.tags, "标签")),
			OccurredAt: occurred,
		})
	}

	if len(pendings) == 0 {
		if len(fails) > 0 {
			// 全部行都失败时也回完整报告，让前端弹窗逐行展示原因，而不是只弹一句 toast。
			response.Success(c, gin.H{"success": 0, "failed": len(fails), "errors": fails})
			return
		}
		response.ErrorBadRequest(c, "文件没有有效数据行")
		return
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		for _, row := range pendings {
			led := Ledger{
				MemberID: row.MemberID, Delta: row.Delta, Category: row.Category,
				Reason: row.Reason, Tags: row.Tags, Source: "import",
				OperatorID: c.GetUint("userID"), OperatorName: c.GetString("username"),
				OccurredAt: row.OccurredAt,
			}
			if err := tx.Create(&led).Error; err != nil {
				return fmt.Errorf("第 %d 行写入失败: %w", row.Line, err)
			}
		}
		return nil
	})
	if err != nil {
		response.ErrorInternal(c, "导入失败，已回滚："+err.Error())
		return
	}

	audit.Log(db, c, "pointshub_ledger_import", "ledger", 0,
		fmt.Sprintf("导入积分流水：成功 %d 条，失败 %d 条", len(pendings), len(fails)))
	response.Success(c, gin.H{"success": len(pendings), "failed": len(fails), "errors": fails})
}

// ledgerCols 是表头识别结果；-1 表示该列不存在。
type ledgerCols struct {
	code     int
	name     int
	typeCol  int
	amount   int
	category int
	reason   int
	tags     int
	occurred int
}

func newLedgerCols() ledgerCols {
	return ledgerCols{code: -1, name: -1, typeCol: -1, amount: -1, category: -1, reason: -1, tags: -1, occurred: -1}
}

func ledgerColumnIndex(header []string) ledgerCols {
	idx := newLedgerCols()
	for i, raw := range header {
		h := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
		switch h {
		case "编号", "工号", "成员编号", "员工编号", "code":
			idx.code = i
		case "姓名", "成员", "员工", "name":
			idx.name = i
		case "类型", "积分类型", "奖惩类型", "type":
			idx.typeCol = i
		case "分值", "积分", "分数", "amount", "value":
			idx.amount = i
		case "分类", "category":
			idx.category = i
		case "事由", "原因", "备注", "reason", "remark", "note":
			idx.reason = i
		case "标签", "tags", "tag":
			idx.tags = i
		case "时间", "发生时间", "occurred_at", "time":
			idx.occurred = i
		}
	}
	return idx
}

// cellAt 安全取列；idx<0 时返回空串。
func ledgerCell(rec []string, idx int, _ string) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}

// parseLedgerDirection 把各种写法归一成奖励/处罚。
func parseLedgerDirection(s string) (reward bool, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return false, false
	}
	switch {
	case strings.ContainsAny(s, "奖+加"):
		return true, true
	case strings.ContainsAny(s, "罚-减扣"):
		return false, true
	}
	return false, false
}

func splitTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case '/', '、', ';', '；', '|':
			return true
		}
		return false
	})
	return normalizeTags(parts)
}

func parseLedgerTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{"2006-01-02 15:04", "2006/01/02 15:04", "2006-01-02 15:04:05", "2006/01/02 15:04:05", "2006-01-02", "2006/01/02"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
