package apksim

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type DatabaseInfo struct {
	Package string
	Slot    string
	Name    string
	Path    string
	Size    int64
}

type DBQueryResult struct {
	Columns []string
	Rows    []map[string]any
	RawJSON string
}

// ListDatabases 扫描 cache/data/<pkg>/<slot>/ 下的 SQLite 数据库文件（跳过 wal/shm/journal 附属文件）。
func ListDatabases(env EnvInfo) []DatabaseInfo {
	if runtime.GOOS == "js" || env.StateDir == "" {
		return nil
	}
	dataRoot := filepath.Join(env.StateDir, "cache", "data")
	pkgEntries, err := os.ReadDir(dataRoot)
	if err != nil {
		return nil
	}
	var out []DatabaseInfo
	for _, pkg := range pkgEntries {
		if !pkg.IsDir() {
			continue
		}
		pkgDir := filepath.Join(dataRoot, pkg.Name())
		slotEntries, err := os.ReadDir(pkgDir)
		if err != nil {
			continue
		}
		for _, sl := range slotEntries {
			if !sl.IsDir() || strings.HasSuffix(sl.Name(), ".device") {
				continue
			}
			slotDir := filepath.Join(pkgDir, sl.Name())
			_ = filepath.WalkDir(slotDir, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() {
					return nil
				}
				if !isSQLiteFile(path, d.Name()) {
					return nil
				}
				var size int64
				if fi, err := d.Info(); err == nil {
					size = fi.Size()
				}
				rel, err := filepath.Rel(slotDir, path)
				if err != nil {
					rel = d.Name()
				}
				out = append(out, DatabaseInfo{
					Package: pkg.Name(),
					Slot:    sl.Name(),
					Name:    rel,
					Path:    path,
					Size:    size,
				})
				return nil
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		if out[i].Slot != out[j].Slot {
			return out[i].Slot < out[j].Slot
		}
		return out[i].Name < out[j].Name
	})
	return out
}

const sqliteMagicHeader = "SQLite format 3\x00"

// 通过文件头 magic bytes 识别真实 SQLite 数据库（覆盖无后缀的 Room DB、.workdb 等）。
func isSQLiteFile(path, name string) bool {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, "-wal") || strings.HasSuffix(lower, "-shm") || strings.HasSuffix(lower, "-journal") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var buf [16]byte
	n, err := f.Read(buf[:])
	if err != nil || n < 16 {
		return false
	}
	return string(buf[:]) == sqliteMagicHeader
}

// RevealInFinder 在 macOS Finder 中定位并选中指定文件或目录。
func RevealInFinder(targetPath string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("仅支持在 macOS 中打开 Finder")
	}
	p := strings.TrimSpace(targetPath)
	if p == "" {
		return fmt.Errorf("路径为空")
	}
	return exec.Command("open", "-R", p).Start()
}

func quoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func runSQLiteJSON(dbPath, query string) (*DBQueryResult, error) {
	if runtime.GOOS == "js" {
		return nil, fmt.Errorf("浏览器预览模式不支持读取本地 SQLite 数据库")
	}
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("未找到 sqlite3 可执行文件")
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("SQL 查询为空")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sqliteBin, "-readonly", "-json", dbPath, q)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		if trimmed != "" {
			return nil, fmt.Errorf("sqlite3 查询失败: %s", trimmed)
		}
		return nil, fmt.Errorf("sqlite3 查询失败: %w", err)
	}
	if trimmed == "" {
		return &DBQueryResult{RawJSON: "[]"}, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
		return nil, fmt.Errorf("解析 SQLite JSON 输出失败: %w", err)
	}
	var cols []string
	seen := map[string]bool{}
	for _, r := range rows {
		for k := range r {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	sort.Strings(cols)
	return &DBQueryResult{
		Columns: cols,
		Rows:    rows,
		RawJSON: trimmed,
	}, nil
}

// ListTables 读取指定 SQLite 数据库中的所有用户表名。
func ListTables(dbPath string) ([]string, error) {
	res, err := runSQLiteJSON(dbPath, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name;`)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		if name, ok := r["name"].(string); ok && name != "" {
			tables = append(tables, name)
		}
	}
	return tables, nil
}

// QueryTableRows 以只读模式查询指定表前 limit 行数据。
func QueryTableRows(dbPath, table string, limit int) (*DBQueryResult, error) {
	t := strings.TrimSpace(table)
	if t == "" {
		return nil, fmt.Errorf("未指定表名")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	sql := fmt.Sprintf("SELECT * FROM %s LIMIT %d;", quoteIdent(t), limit)
	return runSQLiteJSON(dbPath, sql)
}

// RunReadOnlySQL 以 sqlite3 -readonly 模式执行自定义查询（禁止写入）。
func RunReadOnlySQL(dbPath, query string) (*DBQueryResult, error) {
	return runSQLiteJSON(dbPath, query)
}
