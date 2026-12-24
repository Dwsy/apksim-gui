package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestShellNavigationAndBanners(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Size(1180, 760))

	// 默认首页：应用管理
	if app.Find("text:刷新应用与图标") == nil {
		t.Fatal("expected apps manager view as default home")
	}

	// 启动配置 Sheet（由顶栏「导入 APK」唤起）
	app.Press("id:content-header >> role:button 导入 APK")
	if app.Find("text:设备与窗口") == nil {
		t.Fatal("expected 设备与窗口 FormSection on launch sheet")
	}
	if app.Find("text:注：启动器自动注入 TMPDIR=/tmp") == nil {
		t.Fatal("expected TMPDIR=/tmp note on launch sheet")
	}
	if app.Find("role:button 保存") == nil {
		t.Fatal("expected inline save button on launch sheet")
	}
	app.Press("role:button 返回")

	// 实例 Master-Detail 工作台
	app.Press("id:sidebar-panel >> text:实例")
	if app.Find("text:当前无运行中实例") == nil {
		t.Fatal("expected instances workbench empty state")
	}
	if app.Find("id:empty-actions >> text:导入 APK") == nil {
		t.Fatal("expected 导入 APK action on instances empty state")
	}

	// 流媒体服务（保存配置 + 启动 apksim serve）
	app.Press("id:sidebar-panel >> text:流媒体服务")
	if app.Find("role:button 保存配置") == nil {
		t.Fatal("expected save config button on serve view")
	}
	if app.Find("role:button 启动 apksim serve") == nil {
		t.Fatal("expected start serve button on mirror view")
	}

	// 系统 -> 数据槽（数据库检查 + 数据槽）
	app.Press("id:sidebar-panel >> text:数据槽")
	if app.Find("text:未发现 SQLite 数据库") == nil && app.Find("text:选择数据库") == nil {
		t.Fatal("expected database inspector view")
	}

	// 系统 -> 设置
	app.Press("id:sidebar-panel >> text:设置")
	if app.Find("text:外观主题") == nil {
		t.Fatal("expected appearance settings")
	}
}

func TestCompactWindowRenders(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Size(640, 720))
	if app.Find("role:button Navigation") == nil {
		t.Fatal("expected compact navigation toggle button under 720px")
	}
}
