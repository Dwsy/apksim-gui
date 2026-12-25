package apksim

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInspectorPreservesSQLiteColumnsAndNumbers(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	path := filepath.Join(t.TempDir(), "empty.sqlite")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := RunReadOnlySQL(t.Context(), path, "SELECT 9223372036854775807 AS z, NULL AS a, -9223372036854775808 AS z")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Columns, []string{"z", "a", "z"}) || len(r.Rows) != 1 {
		t.Fatalf("columns=%q, rows=%d", r.Columns, len(r.Rows))
	}
	vals := r.Rows[0].Values
	if fmt.Sprint(vals[0]) != "9223372036854775807" || vals[1] != nil || fmt.Sprint(vals[2]) != "-9223372036854775808" {
		t.Fatalf("values=%v", vals)
	}
	for query, want := range map[string]string{
		"WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<500) SELECT i FROM n": "500",
		"SELECT hex(zeroblob(2200000))": "4 MiB",
	} {
		if _, err := RunReadOnlySQL(t.Context(), path, query); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("limit not explained: %v", err)
		}
	}
	r, err = RunReadOnlySQL(t.Context(), path, "SELECT 'recovered' AS state")
	if err != nil || r.Rows[0].Values[0] != "recovered" {
		t.Fatalf("query after limit: %v, %v", r, err)
	}
}

func TestDatabaseInspectorReadOnly(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	root := t.TempDir()
	dbDir := filepath.Join(root, "cache", "data", "com.example.demo", "default", "databases")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dbDir, "app.db")
	// sidecar should be ignored
	_ = os.WriteFile(dbPath+"-wal", []byte("wal"), 0o600)

	cmd := exec.Command(sqliteBin, dbPath, "CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT); INSERT INTO users(name) VALUES ('alice'), ('bob');")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seed db failed: %v: %s", err, string(out))
	}

	if err := os.Symlink(dbPath, filepath.Join(dbDir, "linked.sqlite")); err != nil {
		t.Fatal(err)
	}

	dbs := ListDatabases(EnvInfo{StateDir: root})
	if len(dbs) != 1 || dbs[0].Package != "com.example.demo" || dbs[0].Slot != "default" {
		t.Fatalf("unexpected databases: %+v", dbs)
	}

	tables, err := ListTables(t.Context(), dbPath)
	if err != nil || len(tables) != 1 || tables[0] != "users" {
		t.Fatalf("unexpected tables: %v err=%v", tables, err)
	}

	res, err := QueryTableRows(t.Context(), dbPath, "users", 10)
	if err != nil || len(res.Rows) != 2 {
		t.Fatalf("unexpected rows: %+v err=%v", res, err)
	}

	if _, err := RunReadOnlySQL(t.Context(), dbPath, "DELETE FROM users;"); err == nil {
		t.Fatalf("expected readonly sqlite error on DELETE")
	}
}
