package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func inspectorFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APKSIM_HOME", root)
	sqlite, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 unavailable")
	}
	for i, name := range []string{"alpha", "beta"} {
		dir := filepath.Join(root, "cache", "data", "org.example.fixture", fmt.Sprintf("demo-%d", i+1), "databases")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		sql := fmt.Sprintf("CREATE TABLE t(z INTEGER, a TEXT); INSERT INTO t VALUES (9223372036854775807, '%s row'); CREATE TABLE z_notes(note TEXT); INSERT INTO z_notes VALUES ('note fixture');", name)
		if out, err := exec.Command(sqlite, filepath.Join(dir, name+".db"), sql).CombinedOutput(); err != nil {
			t.Fatalf("seed: %v: %s", err, out)
		}
	}
	return root
}

func TestInspectorKeepsExactSlot(t *testing.T) {
	inspectorFixture(t)
	var s *appState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = newAppState(cx)
		return core.Text{Content: "fixture"}
	})
	app.WaitUntil(4*time.Second, func() bool { return len(s.databases.GetUntracked()) == 2 })
	s.openDatabaseForTarget("org.example.fixture", "demo-3", "", "")
	if path := s.selectedDB.GetUntracked(); path != "" {
		t.Fatalf("absent demo-3 opened another slot: %s", path)
	}
	s.openDatabaseForTarget("org.example.fixture", "demo-2", "", "")
	if filepath.Base(s.selectedDB.GetUntracked()) != "beta.db" {
		t.Fatal("did not open demo-2")
	}
}

func TestInspectorQueryThroughApp(t *testing.T) {
	inspectorFixture(t)
	app := nsgotest.Start(t, Root, nsgotest.Size(1440, 900))
	app.Press("id:sidebar-panel >> role:button 数据槽")
	app.WaitFor("role:button org.example.fixture demo-1 databases/alpha.db", 4*time.Second)
	app.Press("role:button org.example.fixture demo-1 databases/alpha.db")
	app.WaitFor("text:alpha row", 4*time.Second)
	app.WaitFor("text:9223372036854775807", 4*time.Second)
	app.WaitFor("text:数据表", 2*time.Second)
	app.Press("label:选择数据表")
	app.WaitFor("role:option z_notes", 3*time.Second)
	app.Press("role:option z_notes")
	app.WaitFor("text:note fixture", 4*time.Second)
	const field = "label:只读 SQL 查询"
	app.Clear(field)
	app.Type(field, "SELECT z AS z_id, a AS label, 42 AS z_id FROM t")
	app.Press("role:button 执行查询")
	app.WaitFor("text:查询结果 (1 行 · 3 列)", 4*time.Second)
	app.WaitFor("text:自定义 SQL", 2*time.Second)
	app.Press("id:db-cell-0-2")
	app.WaitFor("text:单元格内容", 2*time.Second)
	checkColumns := func() {
		t.Helper()
		for col := range 3 {
			h := app.Find(fmt.Sprintf("id:db-header-%d", col)).WindowFrame()
			v := app.Find(fmt.Sprintf("id:db-cell-0-%d", col)).WindowFrame()
			if dx := h.Origin.X - v.Origin.X; dx < -1.5 || dx > 1.5 {
				t.Fatalf("column %d: header x=%v cell x=%v", col, h.Origin.X, v.Origin.X)
			}
		}
	}
	checkColumns()
	app.Screenshot("db-inspector-exact-row")
	app.Resize(1180, 760)
	app.WaitFor("text:单元格内容", 3*time.Second)
	checkColumns()
	app.Screenshot("db-inspector-compact")
	app.Press("role:button org.example.fixture demo-2 databases/beta.db")
	app.WaitFor("text:beta row", 4*time.Second)
	if app.Exists("text:单元格内容") {
		t.Fatal("cell inspector was not cleared on switch")
	}
}

func TestInspectorRoutesByLiveSlotOwner(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS runtime slot lock")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	root := inspectorFixture(t)
	pkgDir := filepath.Join(root, "cache", "data", "org.example.fixture")
	child := exec.Command("python3", "-u", "-c", `import fcntl, socket, sys
with open(sys.argv[1], "a") as lock, socket.socket() as port:
    fcntl.lockf(lock, fcntl.LOCK_EX)
    port.bind(("127.0.0.1", 0))
    port.listen(1)
    print(port.getsockname()[1])
    sys.stdin.read()
`, filepath.Join(pkgDir, "demo-2", ".lock"))
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = child.Wait() })
	port, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pidDir := filepath.Join(root, "tmp", strconv.Itoa(child.Process.Pid))
	if err := os.MkdirAll(pidDir, 0700); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"control.port": strings.TrimSpace(port), "launch.info": "apk=/fixture/inspector.apk\ndevice=phone\nowner=inspector-test\n", "first-frame": ""} {
		if err := os.WriteFile(filepath.Join(pidDir, key), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app := nsgotest.Start(t, Root, nsgotest.Size(1440, 900))
	app.Press("id:sidebar-panel >> role:button 实例")
	app.WaitFor("role:tab 概览", 5*time.Second)
	app.Press("role:tab 概览")
	app.WaitFor("role:button 检查数据库", 5*time.Second)
	app.Press("role:button 检查数据库")
	app.WaitFor("text:beta row", 4*time.Second)
	if _, err := os.Stat(filepath.Join(pkgDir, "demo-1", ".lock")); !os.IsNotExist(err) {
		t.Fatalf("browsing an idle slot created a lock file: %v", err)
	}
}

func TestInspectorLatestQueryWins(t *testing.T) {
	inspectorFixture(t)
	var s *appState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s = newAppState(cx)
		return renderSlotsView(cx, s)
	}, nsgotest.Size(1280, 800))
	app.WaitFor("role:button org.example.fixture demo-1 databases/alpha.db", 4*time.Second)
	app.Press("role:button org.example.fixture demo-1 databases/alpha.db")
	app.WaitFor("text:alpha row", 4*time.Second)
	s.dbSQL.Set("WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<1800000) SELECT 'earlier request' AS marker FROM n WHERE i=1800000")
	app.Press("role:button 执行查询")
	app.Press("role:button org.example.fixture demo-2 databases/beta.db")
	app.WaitFor("text:beta row", 4*time.Second)
	s.dbSQL.Set("WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<1800000) SELECT 'superseded' AS marker FROM n WHERE i=1800000")
	app.Press("role:button 执行查询")
	s.dbSQL.Set("SELECT 'latest submission' AS marker")
	app.Press("role:button 执行查询")
	app.WaitFor("id:db-cell-0-0 >> text:\"latest submission\"", 4*time.Second)
	// Neither a previous database nor a superseded query may publish a late result.
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		app.Settle()
		if app.Exists("id:db-cell-0-0 >> text:\"earlier request\"") || app.Exists("id:db-cell-0-0 >> text:\"superseded\"") {
			t.Fatal("earlier SQL result replaced selected database")
		}
		time.Sleep(12 * time.Millisecond)
	}
}
