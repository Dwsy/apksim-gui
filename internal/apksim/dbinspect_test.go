package apksim

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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

	dbs := ListDatabases(EnvInfo{StateDir: root})
	if len(dbs) != 1 || dbs[0].Package != "com.example.demo" || dbs[0].Slot != "default" {
		t.Fatalf("unexpected databases: %+v", dbs)
	}

	tables, err := ListTables(dbPath)
	if err != nil || len(tables) != 1 || tables[0] != "users" {
		t.Fatalf("unexpected tables: %v err=%v", tables, err)
	}

	res, err := QueryTableRows(dbPath, "users", 10)
	if err != nil || len(res.Rows) != 2 {
		t.Fatalf("unexpected rows: %+v err=%v", res, err)
	}

	if _, err := RunReadOnlySQL(dbPath, "DELETE FROM users;"); err == nil {
		t.Fatalf("expected readonly sqlite error on DELETE")
	}
}
