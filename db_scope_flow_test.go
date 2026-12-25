package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func seedScrollableDB(t *testing.T, slot string, marker string) string {
	t.Helper()
	dir := filepath.Join(slot, "databases")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "00_probe.db")
	var sql strings.Builder
	fmt.Fprintf(&sql, "CREATE TABLE a_rows(id INTEGER, marker TEXT, long_value TEXT, detail TEXT, second TEXT, third TEXT, fourth TEXT); WITH RECURSIVE nums(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM nums WHERE i<80) INSERT INTO a_rows SELECT i, '%s', printf('%%080d',i), printf('%%080d',i+10), printf('%%080d',i+20), printf('%%080d',i+30), printf('%%080d',i+40) FROM nums;", marker)
	for i := range 65 {
		fmt.Fprintf(&sql, "CREATE TABLE t%02d(a INTEGER); INSERT INTO t%02d VALUES (%d);", i, i, i)
	}
	if out, err := exec.Command("sqlite3", path, sql.String()).CombinedOutput(); err != nil {
		t.Fatalf("seed: %v: %s", err, out)
	}
	for i := range 40 {
		if out, err := exec.Command("sqlite3", filepath.Join(dir, fmt.Sprintf("probe-%02d.db", i)), "CREATE TABLE note(value TEXT);").CombinedOutput(); err != nil {
			t.Fatalf("seed catalog: %v: %s", err, out)
		}
	}
	return path
}

func assertScroll(t *testing.T, app *nsgotest.App, id string, x, y core.Points) {
	t.Helper()
	got := app.Find(id).Offset
	if dx, dy := got.X-x, got.Y-y; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
		t.Fatalf("%s scroll: got %v want (%v,%v)", id, got, x, y)
	}
}

func TestInspectorScrollSurvivesRefreshAndSameSQL(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	root := t.TempDir()
	t.Setenv("APKSIM_HOME", root)
	slot := filepath.Join(root, "cache", "data", "org.example.fixture", "scroll-1")
	path := seedScrollableDB(t, slot, "scroll-probe")
	var s *appState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		_ = workspaceui.Apply(cx)
		s = newAppState(cx)
		return renderSlotsView(cx, s)
	}, nsgotest.Size(1720, 800))
	app.WaitFor("role:button org.example.fixture scroll-1 databases/00_probe.db", 5*time.Second)
	app.Press("role:button org.example.fixture scroll-1 databases/00_probe.db")
	app.WaitFor("id:db-cell-0-1 >> text:scroll-probe", 4*time.Second)
	const catalog = "id:db-catalog-scroll"
	const tables = "id:db-tables-scroll"
	const results = "id:db-result-scroll"
	const horizontal = "id:db-result-horizontal"
	app.ScrollTo(catalog, core.Point{Y: 260})
	app.ScrollTo(tables, core.Point{Y: 330})
	app.ScrollTo(results, core.Point{Y: 310})
	app.ScrollTo(horizontal, core.Point{X: 340})
	for _, v := range []struct {
		id   string
		x, y core.Points
	}{{catalog, 0, 260}, {tables, 0, 330}, {results, 0, 310}, {horizontal, 340, 0}} {
		assertScroll(t, app, v.id, v.x, v.y)
	}
	t.Logf("initial scrolls catalog=%v table=%v results=%v horizontal=%v", app.Find(catalog).Offset, app.Find(tables).Offset, app.Find(results).Offset, app.Find(horizontal).Offset)
	// The original bug remounted the workbench on each uptime update.
	for i := range 3 {
		s.instances.Set([]apksim.Instance{{PID: 123, Package: "org.example.fixture", Slot: "scroll-1", Status: "running", Uptime: fmt.Sprintf("%ds", i)}})
		app.Settle()
		assertScroll(t, app, catalog, 0, 260)
		assertScroll(t, app, tables, 0, 330)
		assertScroll(t, app, results, 0, 310)
		assertScroll(t, app, horizontal, 340, 0)
	}
	s.refresh()
	app.Settle()
	app.WaitUntil(4*time.Second, func() bool { return len(s.databases.GetUntracked()) == 41 })
	time.Sleep(250 * time.Millisecond)
	app.Settle()
	assertScroll(t, app, catalog, 0, 260)
	assertScroll(t, app, tables, 0, 330)
	assertScroll(t, app, results, 0, 310)
	assertScroll(t, app, horizontal, 340, 0)
	// Same SQL refresh must not blank the scroll while SQLite is in flight.
	prior := s.dbResult.GetUntracked()
	app.Press("role:button 执行查询")
	app.WaitUntil(4*time.Second, func() bool { return !s.dbReading.GetUntracked() && s.dbResult.GetUntracked() != prior })
	assertScroll(t, app, results, 0, 310)
	assertScroll(t, app, horizontal, 340, 0)
	// Table rail keeps its position when a different table is chosen.
	s.selectDBTable("t30")
	app.WaitFor("text:查询结果 (1 行 · 1 列)", 4*time.Second)
	assertScroll(t, app, tables, 0, 330)
	assertScroll(t, app, results, 0, 0)
	assertScroll(t, app, horizontal, 0, 0)
	if s.selectedDB.GetUntracked() != path {
		t.Fatal("refresh switched database")
	}
	t.Log("catalog/table/result offsets survive poll, rescan and repeated SQL; new table resets result only")
}

func TestRealInstanceDatabaseScope(t *testing.T) {
	if os.Getenv("APKSIM_E2E") != "1" {
		t.Skip("set APKSIM_E2E=1 to test two isolated engine instances")
	}
	env := apksim.DiscoverEnv()
	apk := os.Getenv("APKSIM_E2E_APK")
	if apk == "" {
		version := strings.Fields(env.Version)
		if len(version) < 2 {
			t.Fatal("apksim version unavailable")
		}
		apk = filepath.Join(env.StateDir, "testapp-"+version[1]+".apk")
	}
	if _, err := os.Stat(apk); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APKSIM_HOME", t.TempDir())
	t.Setenv("APKSIM_NO_TRAIN", "1")
	t.Setenv("APKSIM_STANDBY", "0")
	var s *appState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		_ = workspaceui.Apply(cx)
		s = newAppState(cx)
		return renderApp(cx, s)
	}, nsgotest.Size(1440, 900))
	defer func() {
		deadline := time.Now().Add(25 * time.Second)
		stopped := map[int]bool{}
		for len(s.procs.ManagedPIDs()) > 0 && time.Now().Before(deadline) {
			for _, it := range apksim.ListInstances(s.env) {
				if it.ControlPort > 0 && !stopped[it.PID] {
					_, err := apksim.SendControl(it.ControlPort, "quit", 2*time.Second)
					if err == nil {
						stopped[it.PID] = true
					}
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		if len(s.procs.ManagedPIDs()) > 0 {
			t.Error("isolated sample processes did not finish via control quit")
		}
	}()
	opts := apksim.DefaultLaunchOptions()
	opts.APK = apk
	opts.AdbMode = "off"
	opts.WindowMode = "headless"
	opts.NoNetwork = true
	opts.Owner = "apksim-gui-db-e2e"
	pids := []int{}
	for _, prefix := range []string{"alphadb", "betadb"} {
		opts.DataSlots = prefix
		s.startOne(opts)
		id := s.launchSeq
		app.WaitUntil(45*time.Second, func() bool { return launchAttemptByID(s.launchAttempts.GetUntracked(), id).Status == launchReady })
		pids = append(pids, launchAttemptByID(s.launchAttempts.GetUntracked(), id).PID)
	}
	slots := apksim.ListSlots(s.env)
	paths := make([]string, 2)
	targets := make([]apksim.SlotInfo, 2)
	for i, pid := range pids {
		for _, slot := range slots {
			if slot.HeldBy(pid) {
				targets[i] = slot
				break
			}
		}
		if targets[i].Path == "" {
			t.Fatalf("no engine lock for PID %d", pid)
		}
		paths[i] = seedScrollableDB(t, targets[i].Path, fmt.Sprintf("instance-%d", i+1))
	}
	s.refresh()
	app.WaitUntil(5*time.Second, func() bool { return len(s.databases.GetUntracked()) >= 82 })
	app.Press("id:sidebar-panel >> role:button 实例")
	s.selectInstancePID(pids[0])
	app.Settle()
	app.Press("role:tab 数据库")
	t.Logf("tab=%q section=%q PID=%d target=%+v", s.instanceTab.GetUntracked(), s.section.GetUntracked(), s.selectedPID.GetUntracked(), s.dbTarget.GetUntracked())
	app.WaitUntil(5*time.Second, func() bool { return s.dbTarget.GetUntracked().Path == targets[0].Path })
	label := func(i int) string {
		return fmt.Sprintf("role:button %s %s databases/00_probe.db", targets[i].Package, targets[i].Name)
	}
	app.Press(label(0))
	app.WaitFor("id:db-cell-0-1 >> text:instance-1", 4*time.Second)
	if app.Exists(label(1)) {
		t.Fatal("other slot visible in scoped workbench")
	}
	app.ScrollTo("id:db-catalog-scroll", core.Point{Y: 250})
	app.ScrollTo("id:db-result-scroll", core.Point{Y: 280})
	app.ScrollTo("id:db-result-horizontal", core.Point{X: 310})
	// Ensure two real wall-clock auto-refresh cycles update this instance.
	initial := s.selectedInstanceUntracked().Uptime
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		app.Settle()
	}
	if s.selectedInstanceUntracked().Uptime == initial {
		t.Fatal("instance uptime did not update")
	}
	assertScroll(t, app, "id:db-catalog-scroll", 0, 250)
	assertScroll(t, app, "id:db-result-scroll", 0, 280)
	assertScroll(t, app, "id:db-result-horizontal", 310, 0)
	app.Screenshot("instance-db-scroll")
	// A stale query and an explicit cross-slot selection must not leak.
	s.dbSQL.Set("WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<1800000) SELECT 'stale-first' AS marker FROM n WHERE i=1800000")
	s.runDBSQL()
	s.selectInstancePID(pids[1])
	app.WaitUntil(5*time.Second, func() bool { return s.dbTarget.GetUntracked().Path == targets[1].Path })
	app.Press(label(1))
	app.WaitFor("id:db-cell-0-1 >> text:instance-2", 4*time.Second)
	s.selectDatabase(paths[0])
	app.Settle()
	if s.selectedDB.GetUntracked() != paths[1] || app.Exists(label(0)) || app.Exists("text:stale-first") {
		t.Fatal("other slot or late result leaked")
	}
	assertScroll(t, app, "id:db-result-scroll", 0, 0)
	s.dbSQL.Set("SELECT * FROM a_rows WHERE 0")
	s.runDBSQL()
	app.WaitFor("text:空结果集", 3*time.Second)
	s.dbSQL.Set("SELECT * FROM deliberately_absent")
	s.runDBSQL()
	app.WaitUntil(3*time.Second, func() bool { return strings.Contains(s.dbError.GetUntracked(), "deliberately_absent") })
	s.selectDBTable("a_rows")
	app.WaitFor("id:db-cell-0-1 >> text:instance-2", 4*time.Second)
	app.Screenshot("instance-db-other-slot")
	// The scope must close on lost lock, not silently pick a different slot.
	for _, it := range apksim.ListInstances(s.env) {
		if it.PID == pids[1] {
			_, err := apksim.SendControl(it.ControlPort, "quit", 2*time.Second)
			// quit can close its TCP connection before replying; the lock
			// readback below is the actual exit criterion.
			if err != nil {
				t.Logf("quit reply: %v", err)
			}
		}
	}
	app.WaitUntil(8*time.Second, func() bool { return !targets[1].HeldBy(pids[1]) })
	s.syncInstanceDatabase()
	app.Settle()
	if s.dbTarget.GetUntracked().Path == targets[1].Path || s.selectedDB.GetUntracked() == paths[1] {
		t.Fatal("released slot still exposed")
	}
	t.Logf("two real PID locks %d/%s and %d/%s; scroll stable, isolated async/empty/error/recovery checks passed", pids[0], targets[0].Name, pids[1], targets[1].Name)
}
