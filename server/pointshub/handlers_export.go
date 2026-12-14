package pointshub

import (
	"strconv"
	"strings"
	"time"

	"github.com/TechFunWay/fungo/core/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 报表导出 Excel：CSV 带 BOM；文本经公式注入防护，程序产出的数值用 Numeric 列（FR-023）。

func txt(s string) utils.CSVCell { return utils.CSVCell{Value: s} }
func num(v int) utils.CSVCell    { return utils.CSVCell{Value: strconv.Itoa(v), Numeric: true} }

func handleExportMembers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var rows []Member
		db.Order("id ASC").Find(&rows)
		cells := [][]utils.CSVCell{{txt("编号"), txt("姓名"), txt("部门"), txt("状态"), txt("当前积分"), txt("创建时间")}}
		for i := range rows {
			cells = append(cells, []utils.CSVCell{txt(rows[i].Code), txt(rows[i].Name), txt(rows[i].GroupName), txt(statusLabel(rows[i].Status)), num(balanceOf(db, rows[i].ID)), txt(rows[i].CreatedAt.Format("2006-01-02 15:04"))})
		}
		utils.WriteCSVCells(c, utils.ExportFilename("成员台账", "csv"), cells)
	}
}

func statusLabel(s string) string {
	if s == "disabled" {
		return "离职停用"
	}
	return "正常"
}

func handleExportLedger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 导出与列表共用同一套筛选与排序，导出当前查询结果而不是永远全量。
		q := ledgerFilters(db, c)
		var rows []Ledger
		applyLedgerSort(q, c).Limit(100000).Find(&rows)
		cells := [][]utils.CSVCell{{txt("时间"), txt("成员编号"), txt("成员姓名"), txt("类型"), txt("分值"), txt("备注"), txt("标签"), txt("来源"), txt("操作人")}}
		for i := range rows {
			l := rows[i]
			var m Member
			code, name := "", ""
			if db.First(&m, l.MemberID).Error == nil {
				code, name = m.Code, m.Name
			}
			cells = append(cells, []utils.CSVCell{txt(l.OccurredAt.Format("2006-01-02 15:04")), txt(code), txt(name), txt(l.Category), num(l.Delta), txt(l.Reason), txt(strings.Join(l.Tags, " / ")), txt(l.Source), txt(l.OperatorName)})
		}
		utils.WriteCSVCells(c, utils.ExportFilename("积分流水", "csv"), cells)
	}
}

func handleExportRedemptions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var rows []Redemption
		q := db.Model(&Redemption{})
		if st := strings.TrimSpace(c.Query("status")); st == "pending" || st == "approved" || st == "rejected" {
			q = q.Where("status = ?", st)
		}
		q.Order("id ASC").Limit(100000).Find(&rows)
		cells := [][]utils.CSVCell{{txt("提交时间"), txt("成员编号"), txt("成员姓名"), txt("权益"), txt("数量"), txt("所需积分"), txt("状态"), txt("审核人"), txt("审核时间"), txt("发放时间"), txt("申请备注"), txt("审核备注")}}
		for i := range rows {
			r := rows[i]
			cells = append(cells, []utils.CSVCell{txt(r.CreatedAt.Format("2006-01-02 15:04")), txt(r.MemberCode), txt(r.MemberName), txt(r.RewardName), num(r.Quantity), num(r.TotalCost), txt(redemptionStatusLabel(r.Status)), txt(r.DecidedByName), txt(fmtTime(r.DecidedAt)), txt(fmtTime(r.FulfilledAt)), txt(r.ApplicantRemark), txt(r.DecisionRemark)})
		}
		utils.WriteCSVCells(c, utils.ExportFilename("兑换记录", "csv"), cells)
	}
}

func redemptionStatusLabel(s string) string {
	switch s {
	case "pending":
		return "待审核"
	case "approved":
		return "已发放"
	case "rejected":
		return "已驳回"
	}
	return s
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}
