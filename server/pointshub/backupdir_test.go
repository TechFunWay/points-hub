package pointshub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TechFunWay/fungo/core/backup"
	"github.com/TechFunWay/fungo/core/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type backupDirAPIResp struct {
	Code    int           `json:"code"`
	Message string        `json:"message"`
	Data    backupDirView `json:"data"`
}

func backupDirTestRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/backup-dir", handleGetBackupDir(db))
	r.PUT("/backup-dir", handlePutBackupDir(db))
	return r
}

func callBackupDir(t *testing.T, r *gin.Engine, method, body string) (int, backupDirAPIResp) {
	t.Helper()
	req := httptest.NewRequest(method, "/backup-dir", strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out backupDirAPIResp
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v body=%s", err, w.Body.String())
	}
	return w.Code, out
}

func hasBackupDirCandidate(v backupDirView, path, kind string) bool {
	for _, c := range v.Candidates {
		if c.Path == path && c.Kind == kind {
			return true
		}
	}
	return false
}

// 飞牛模式：候选来自 TRIM_DATA_ACCESSIBLE_PATHS / TRIM_DATA_SHARE_PATHS；只能从中选。
func TestBackupDirFnosCandidatesAndRestriction(t *testing.T) {
	oldDir := config.C.DataDir
	oldFn := config.C.FnOSApp
	config.C.DataDir = filepath.Join(t.TempDir(), "data")
	config.C.FnOSApp = true
	t.Cleanup(func() { config.C.DataDir, config.C.FnOSApp = oldDir, oldFn })
	dataDir := config.C.DataDir
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	auth := filepath.Join(t.TempDir(), "授权备份")
	share := filepath.Join(t.TempDir(), "共享备份")
	for _, p := range []string{auth, share} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", auth+":")
	t.Setenv("TRIM_DATA_SHARE_PATHS", share)

	db := newConfigTestDB(t)
	r := backupDirTestRouter(db)
	code, out := callBackupDir(t, r, http.MethodGet, "")
	if code != http.StatusOK || !out.Data.Fnos || out.Data.IsCustom {
		t.Fatalf("GET 初始视图不符合预期: %d %+v", code, out.Data)
	}
	if !hasBackupDirCandidate(out.Data, auth, "authorized") || !hasBackupDirCandidate(out.Data, share, "share") {
		t.Fatalf("飞牛候选缺授权目录/共享目录: %+v", out.Data.Candidates)
	}
	if out.Data.Dir != defaultBackupDir() {
		t.Fatalf("初始目录应为默认目录: %q want %q", out.Data.Dir, defaultBackupDir())
	}

	// 从授权目录里选 → 成功并保存。
	body, _ := json.Marshal(map[string]string{"path": auth})
	code, out = callBackupDir(t, r, http.MethodPut, string(body))
	if code != http.StatusOK || out.Data.Dir != auth || !out.Data.IsCustom {
		t.Fatalf("选授权目录失败: %d %+v", code, out)
	}
	if got := sysGet(db, sysKeyBackupDir, ""); got != auth {
		t.Fatalf("backup_dir 没落库: %q", got)
	}

	// 不在授权列表里的任意路径 → 400。
	outside := filepath.Join(t.TempDir(), "outside")
	body, _ = json.Marshal(map[string]string{"path": outside})
	if code, out = callBackupDir(t, r, http.MethodPut, string(body)); code != http.StatusBadRequest {
		t.Fatalf("飞牛模式选未授权目录应 400，得到 %d %+v", code, out)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("被拒的未授权目录不应被创建: %v", err)
	}

	// 空串恢复默认。
	code, out = callBackupDir(t, r, http.MethodPut, `{"path":""}`)
	if code != http.StatusOK || out.Data.Dir != defaultBackupDir() || out.Data.IsCustom {
		t.Fatalf("恢复默认失败: %d %+v", code, out.Data)
	}

	// 缺 path / null → 400。
	if code, _ = callBackupDir(t, r, http.MethodPut, `{}`); code != http.StatusBadRequest {
		t.Fatalf("缺 path 应 400，得到 %d", code)
	}
	if code, _ = callBackupDir(t, r, http.MethodPut, `{"path":null}`); code != http.StatusBadRequest {
		t.Fatalf("path=null 应 400，得到 %d", code)
	}
}

// 非飞牛：可自定义绝对路径，但相对路径 / 根目录 / 文件 / db 目录都要拒绝。
func TestBackupDirDesktopValidation(t *testing.T) {
	oldDir := config.C.DataDir
	oldFn := config.C.FnOSApp
	oldDev := config.C.DeviceType
	config.C.DataDir = filepath.Join(t.TempDir(), "data")
	config.C.FnOSApp = false
	config.C.DeviceType = ""
	t.Cleanup(func() { config.C.DataDir, config.C.FnOSApp, config.C.DeviceType = oldDir, oldFn, oldDev })
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	dataDir := config.C.DataDir
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	db := newConfigTestDB(t)
	r := backupDirTestRouter(db)

	code, out := callBackupDir(t, r, http.MethodGet, "")
	if code != http.StatusOK || out.Data.Fnos {
		t.Fatalf("桌面模式 GET 失败: %d %+v", code, out.Data)
	}
	for _, c := range out.Data.Candidates {
		if c.Kind == "authorized" || c.Kind == "share" {
			t.Fatalf("桌面模式不应出现飞牛候选: %+v", c)
		}
	}

	for _, bad := range []string{"relative/path", "/", filepath.Join(dataDir, "db"), filepath.Join(dataDir, "db", "nested")} {
		body, _ := json.Marshal(map[string]string{"path": bad})
		if code, out = callBackupDir(t, r, http.MethodPut, string(body)); code != http.StatusBadRequest {
			t.Fatalf("非法目录 %q 应 400，得到 %d %+v", bad, code, out)
		}
	}
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"path": file})
	if code, out = callBackupDir(t, r, http.MethodPut, string(body)); code != http.StatusBadRequest {
		t.Fatalf("选文件应 400，得到 %d %+v", code, out)
	}

	custom := filepath.Join(t.TempDir(), "我的备份")
	body, _ = json.Marshal(map[string]string{"path": custom})
	code, out = callBackupDir(t, r, http.MethodPut, string(body))
	if code != http.StatusOK || out.Data.Dir != custom || !out.Data.IsCustom {
		t.Fatalf("桌面选择自定义目录失败: %d %+v", code, out)
	}
	if info, err := os.Stat(custom); err != nil || !info.IsDir() {
		t.Fatalf("自定义目录没有创建出来: %v", err)
	}
}

// 端到端：切目录后 fungo 备份的创建 / 列表真的落到新目录，切回默认又回原目录。
func TestBackupDirDrivesFungoBackupOperations(t *testing.T) {
	oldDir := config.C.DataDir
	oldFn := config.C.FnOSApp
	config.C.DataDir = filepath.Join(t.TempDir(), "data")
	config.C.FnOSApp = false
	t.Cleanup(func() { config.C.DataDir, config.C.FnOSApp = oldDir, oldFn })
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	dataDir := config.C.DataDir
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	db := newConfigTestDB(t)
	// 让 fungo backup 接到这个测试库（它用包级 dbRef 读 backup_dir）。
	api := gin.New()
	backup.RegisterSpaceRoutes(api.Group("/api"), db, dataDir)
	custom := filepath.Join(t.TempDir(), "custom-backups")
	body, _ := json.Marshal(map[string]string{"path": custom})
	code, out := callBackupDir(t, backupDirTestRouter(db), http.MethodPut, string(body))
	if code != http.StatusOK || out.Data.Dir != custom {
		t.Fatalf("PUT 自定义目录失败: %d %+v", code, out)
	}
	if got := backup.Dir(dataDir); got != custom {
		t.Fatalf("fungo backup.Dir 没跟随新目录: %q", got)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/backups", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("创建备份失败: %d %s", w.Code, w.Body.String())
	}
	if files, _ := filepath.Glob(filepath.Join(custom, "backup_*.db")); len(files) != 1 {
		t.Fatalf("新备份没落到自定义目录: %v", files)
	}
	w = httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/backups", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), custom) {
		t.Fatalf("GET /backups 没返回自定义目录: %d %s", w.Code, w.Body.String())
	}

	// 切回默认 → fungo 又用默认目录。
	code, out = callBackupDir(t, backupDirTestRouter(db), http.MethodPut, `{"path":""}`)
	if code != http.StatusOK || out.Data.Dir != defaultBackupDir() {
		t.Fatalf("切回默认失败: %d %+v", code, out)
	}
	if got := backup.Dir(dataDir); got != defaultBackupDir() {
		t.Fatalf("切回默认后 fungo backup.Dir = %q，期望 %q", got, defaultBackupDir())
	}
}
