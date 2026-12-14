package pointshub

import (
	"fmt"
	"strings"
)

// 成员导入按表头识别列（2026-12-11 与租房管理同口径）：
//   - 先读第一行表头，按列名找「编号/姓名/部门」在第几列；
//   - 列顺序随意，多出的列忽略，因此系统导出的成员台账可以直接导回；
//   - 只有缺「编号」或「姓名」才报错，并列出当前表头。

var memberColumnAliases = map[string][]string{
	"编号": {"编号", "工号", "成员编号", "员工编号", "账号", "code"},
	"姓名": {"姓名", "名字", "成员姓名", "员工姓名", "name"},
	"部门": {"部门", "车间", "班级", "分组", "团队", "科室", "group", "group_name"},
}

func normalizeMemberHeader(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\u3000", "")
	return strings.ToLower(s)
}

// memberColumnIndex 返回 列名 → 列序号；只收录认识的列。
func memberColumnIndex(header []string) map[string]int {
	idx := map[string]int{}
	for i, cell := range header {
		key := normalizeMemberHeader(cell)
		if key == "" {
			continue
		}
		for canonical, aliases := range memberColumnAliases {
			if _, exists := idx[canonical]; exists {
				continue
			}
			matched := normalizeMemberHeader(canonical) == key
			for _, a := range aliases {
				if normalizeMemberHeader(a) == key {
					matched = true
					break
				}
			}
			if matched {
				idx[canonical] = i
				break
			}
		}
	}
	return idx
}

// cellAt 安全取单元格。
func cellAt(rec []string, idx map[string]int, col string) string {
	j, ok := idx[col]
	if !ok || j >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[j])
}

// memberHeaderSummary 报错用：列出当前表头。
func memberHeaderSummary(header []string) string {
	parts := []string{}
	for _, h := range header {
		if h = strings.TrimSpace(h); h != "" {
			parts = append(parts, h)
		}
	}
	if len(parts) == 0 {
		return "（表头为空）"
	}
	return strings.Join(parts, "、")
}

// validateMemberHeader 校验必需列，返回可读错误。
func validateMemberHeader(idx map[string]int, header []string) error {
	missing := []string{}
	for _, col := range []string{"编号", "姓名"} {
		if _, ok := idx[col]; !ok {
			missing = append(missing, col)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("表头缺少必需列：%s。第一行必须是表头；当前表头为：%s", strings.Join(missing, "、"), memberHeaderSummary(header))
	}
	return nil
}
