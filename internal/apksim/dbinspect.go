package apksim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

type DBRow struct {
	Values []any
	JSON   json.RawMessage
}

type DBQueryResult struct {
	Columns []string
	Rows    []DBRow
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
				if walkErr != nil || !d.Type().IsRegular() {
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

const (
	maxResultBytes = 4 << 20
	maxResultRows  = 500
)

func runSQLiteJSON(parent context.Context, dbPath, query string) (*DBQueryResult, error) {
	if runtime.GOOS == "js" {
		return nil, fmt.Errorf("浏览器预览模式不支持读取本地 SQLite 数据库")
	}
	sqliteBin := "/usr/bin/sqlite3"
	if runtime.GOOS != "darwin" {
		var err error
		if sqliteBin, err = exec.LookPath("sqlite3"); err != nil {
			return nil, fmt.Errorf("未找到 sqlite3 可执行文件")
		}
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("SQL 查询为空")
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sqliteBin, "-batch", "-init", os.DevNull, "-safe", "-readonly", "-json", dbPath, q)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxResultBytes+1))
	if len(out) > maxResultBytes || readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if len(out) > maxResultBytes {
		return nil, fmt.Errorf("查询结果超过 4 MiB，请减少列或使用 LIMIT")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("sqlite3 查询失败: %s", msg)
		}
		return nil, fmt.Errorf("sqlite3 查询失败: %w", waitErr)
	}
	result := &DBQueryResult{RawJSON: "[]"}
	out = bytes.TrimSpace(out)
	if len(out) == 0 {
		return result, nil
	}
	var objects []json.RawMessage
	if err := json.Unmarshal(out, &objects); err != nil {
		return nil, fmt.Errorf("无法读取单个查询结果: %w", err)
	}
	if len(objects) > maxResultRows {
		return nil, fmt.Errorf("查询结果超过 %d 行，请使用 LIMIT", maxResultRows)
	}
	result.RawJSON = string(out)
	for i, object := range objects {
		dec := json.NewDecoder(bytes.NewReader(object))
		dec.UseNumber()
		if token, err := dec.Token(); err != nil || token != json.Delim('{') {
			return nil, fmt.Errorf("SQLite 返回的第 %d 行格式异常", i+1)
		}
		row := DBRow{JSON: object}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if i == 0 {
				result.Columns = append(result.Columns, key.(string))
			}
			var value any
			if err := dec.Decode(&value); err != nil {
				return nil, err
			}
			row.Values = append(row.Values, value)
		}
		if len(row.Values) != len(result.Columns) {
			return nil, fmt.Errorf("SQLite 返回的第 %d 行列数不一致", i+1)
		}
		result.Rows = append(result.Rows, row)
	}
	return result, nil
}

// ListTables 读取指定 SQLite 数据库中的所有用户表名。
func ListTables(ctx context.Context, dbPath string) ([]string, error) {
	res, err := runSQLiteJSON(ctx, dbPath, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name;`)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		if name, ok := r.Values[0].(string); ok && name != "" {
			tables = append(tables, name)
		}
	}
	return tables, nil
}

// QueryTableRows 以只读模式查询指定表前 limit 行数据。
func QueryTableRows(ctx context.Context, dbPath, table string, limit int) (*DBQueryResult, error) {
	t := strings.TrimSpace(table)
	if t == "" {
		return nil, fmt.Errorf("未指定表名")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	sql := fmt.Sprintf("SELECT * FROM %s LIMIT %d;", quoteIdent(t), limit)
	return runSQLiteJSON(ctx, dbPath, sql)
}

// RunReadOnlySQL 以 sqlite3 -readonly 模式执行自定义查询（禁止写入）。
func RunReadOnlySQL(ctx context.Context, dbPath, query string) (*DBQueryResult, error) {
	return runSQLiteJSON(ctx, dbPath, query)
}
