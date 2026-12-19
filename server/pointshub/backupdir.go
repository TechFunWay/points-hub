package pointshub

// 备份目录设置（REQ-QP-20261219-041）：
//   - 默认仍是 <data-dir>/backups，与老版本完全一致；
//   - 管理员可在「备份与恢复」页从候选目录里选一个（桌面/Docker 还可自定义绝对路径）；
//   - 飞牛安装包只允许从应用授权目录（TRIM_DATA_ACCESSIBLE_PATHS）和应用共享目录
//     （TRIM_DATA_SHARE_PATHS）里选，不能手填任意路径；
//   - 目录选择落 system_configs 的 backup_dir，fungo core/backup 的 Dir() 会读它，
//     列表/新建/上传/恢复/删除/自动备份/整目录数据包全部跟随。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TechFunWay/fungo/core/audit"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const sysKeyBackupDir = "backup_dir"

type backupDirCandidate struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // default / authorized / share / home
}

type backupDirView struct {
	Dir        string               `json:"dir"`
	DefaultDir string               `json:"default_dir"`
	IsCustom   bool                 `json:"is_custom"`
	Fnos       bool                 `json:"fnos"`
	Candidates []backupDirCandidate `json:"candidates"`
	Hint       string               `json:"hint,omitempty"`
}

func backupDirAbs(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(p)
}

func defaultBackupDir() string { return backupDirAbs(filepath.Join(config.C.DataDir, "backups")) }

// fnosBackupDirMode 判断当前是不是飞牛安装包/飞牛网关部署。
// -fnos-app 是明确的飞牛模式；带 TRIM_* 环境变量时也按飞牛处理（便于单测与脚本）。
func fnosBackupDirMode() bool {
	if config.C.FnOSApp || strings.EqualFold(strings.TrimSpace(config.C.DeviceType), "fnos") {
		return true
	}
	return strings.TrimSpace(os.Getenv("TRIM_DATA_ACCESSIBLE_PATHS")) != "" ||
		strings.TrimSpace(os.Getenv("TRIM_DATA_SHARE_PATHS")) != ""
}

func splitEnvPaths(name string) []string {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil
	}
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, p := range filepath.SplitList(raw) {
		p = strings.TrimSpace(p)
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// backupDirCandidates 列出当前部署形态下可选的备份目录。
// 飞牛：默认目录 + 应用共享目录（data-share）+ 应用授权目录（访问权限）。
// 桌面 / Docker：默认目录 + 用户主目录下的 backups/，前端另有「自定义目录…」。
func backupDirCandidates() []backupDirCandidate {
	out := make([]backupDirCandidate, 0, 8)
	seen := map[string]bool{}
	add := func(path, label, kind string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		p := backupDirAbs(path)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, backupDirCandidate{Path: p, Label: label, Kind: kind})
	}
	add(defaultBackupDir(), "默认目录（数据目录下的 backups/）", "default")
	for _, p := range splitEnvPaths("TRIM_DATA_SHARE_PATHS") {
		add(p, "应用授权目录 · 应用文件共享", "share")
	}
	for _, p := range splitEnvPaths("TRIM_DATA_ACCESSIBLE_PATHS") {
		add(p, "应用授权目录 · 已添加访问权限", "authorized")
	}
	if !fnosBackupDirMode() {
		if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
			add(filepath.Join(home, "backups"), "用户主目录下的 backups/", "home")
		}
	}
	return out
}

// currentBackupDir 从库里读当前目录（不调用 backup.Dir，避免视图读取时创建目录）。
func currentBackupDir(db *gorm.DB) string {
	if v := strings.TrimSpace(sysGet(db, sysKeyBackupDir, "")); v != "" && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return defaultBackupDir()
}

func backupDirInfo(db *gorm.DB) backupDirView {
	cur := currentBackupDir(db)
	def := defaultBackupDir()
	fnos := fnosBackupDirMode()
	view := backupDirView{
		Dir:        cur,
		DefaultDir: def,
		IsCustom:   cur != def,
		Fnos:       fnos,
		Candidates: backupDirCandidates(),
	}
	if fnos {
		if len(splitEnvPaths("TRIM_DATA_ACCESSIBLE_PATHS")) == 0 {
			view.Hint = "飞牛安装包只能从应用授权目录里选：上方是应用文件共享目录（默认可读写）；如需其它文件夹，请到 应用中心 → 积分管家 → 应用设置 → 可访问文件 → 添加，保存并重启应用后再来选择。"
		} else {
			view.Hint = "飞牛安装包只能从应用授权目录里选（应用文件共享目录 + 你在「可访问文件」里添加的文件夹）。切换后旧目录里的备份不会自动搬家，需要时请先下载再上传恢复。"
		}
	} else {
		view.Hint = "切换目录后新备份写入新目录，旧目录里的备份不会自动搬家；需要时请先下载，再切回新目录用「上传备份文件」恢复。"
	}
	return view
}

// validateBackupDir 校验并准备一个可写的备份目录。空串表示恢复默认（由调用方处理）。
func validateBackupDir(raw string, fnos bool, candidates []backupDirCandidate) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("请填写绝对路径，例如 /vol1/积分配置/备份")
	}
	clean := filepath.Clean(p)
	if clean == string(filepath.Separator) {
		return "", fmt.Errorf("不能直接用根目录，请指定一个子目录")
	}
	if fnos {
		allowed := false
		for _, cd := range candidates {
			if backupDirAbs(cd.Path) == clean {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", fmt.Errorf("飞牛安装包只能从应用授权目录里选择备份目录")
		}
	}
	// 不允许把备份直接放进主库所在的 db 目录，避免和数据库文件混在一起。
	dbDir := backupDirAbs(filepath.Join(config.C.DataDir, "db"))
	if clean == dbDir || strings.HasPrefix(clean, dbDir+string(filepath.Separator)) {
		return "", fmt.Errorf("不能选择数据库所在的 db 目录")
	}
	if info, err := os.Stat(clean); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("该路径是文件，不是目录")
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("无法访问该目录：%v", err)
	}
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return "", fmt.Errorf("无法创建目录：%v", err)
	}
	probe, err := os.CreateTemp(clean, ".pointshub-write-probe-*")
	if err != nil {
		return "", fmt.Errorf("目录不可写：%v", err)
	}
	probeName := probe.Name()
	_, werr := probe.WriteString("ok")
	cerr := probe.Close()
	_ = os.Remove(probeName)
	if werr != nil {
		return "", fmt.Errorf("目录不可写：%v", werr)
	}
	if cerr != nil {
		return "", fmt.Errorf("目录不可写：%v", cerr)
	}
	return clean, nil
}

func handleGetBackupDir(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		response.Success(c, backupDirInfo(db))
	}
}

func handlePutBackupDir(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Path *string `json:"path"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.Path == nil {
			response.ErrorBadRequest(c, "缺少 path 参数")
			return
		}
		raw := strings.TrimSpace(*req.Path)
		if raw == "" {
			if err := sysSet(db, sysKeyBackupDir, ""); err != nil {
				response.ErrorInternal(c, "恢复默认备份目录失败")
				return
			}
			audit.Log(db, c, "backup_dir_update", "backup", 0, "reset to default")
			response.Success(c, backupDirInfo(db))
			return
		}
		candidates := backupDirCandidates()
		clean, err := validateBackupDir(raw, fnosBackupDirMode(), candidates)
		if err != nil {
			response.ErrorBadRequest(c, err.Error())
			return
		}
		stored := clean
		if clean == defaultBackupDir() {
			stored = ""
		}
		if err := sysSet(db, sysKeyBackupDir, stored); err != nil {
			response.ErrorInternal(c, "保存备份目录失败")
			return
		}
		detail := clean
		if stored == "" {
			detail = "default: " + clean
		}
		audit.Log(db, c, "backup_dir_update", "backup", 0, detail)
		response.Success(c, backupDirInfo(db))
	}
}
