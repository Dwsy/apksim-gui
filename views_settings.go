package main

import (
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderSettingsView(cx *core.Scope, s *appState) core.Node {
	val := func(v string) func() string {
		if v == "" {
			v = "未检测到"
		}
		return func() string { return v }
	}
	aotStatus := "未构建（首次启动会在后台训练 1–2 分钟）"
	if s.env.HasAOTCache {
		aotStatus = "已就绪 (app.aot)"
	}

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: []core.Node{
					workspaceui.InspectorGroup("外观主题",
						workspaceui.AppearanceChoice{
							Value:    s.appearance.Get,
							OnChange: s.setAppearance,
						},
					),
					workspaceui.InspectorGroup("本机 apksim 环境",
						workspaceui.InspectorRow("apksim 版本", val(s.env.Version)),
						workspaceui.InspectorRow("apksim 路径", val(s.env.ApksimPath)),
						workspaceui.InspectorRow("脚本目录", val(s.env.ScriptsDir)),
						workspaceui.InspectorRow("adb 路径", val(s.env.AdbPath)),
						workspaceui.InspectorRow("状态目录", val(s.env.StateDir)),
						workspaceui.InspectorRow("AOT 启动缓存", val(aotStatus)),
					),
					workspaceui.Banner{
						Tone: workspaceui.Neutral,
						Icon: lucide.ShieldCheck,
						Text: "所有外部命令均使用 exec.Command 参数数组调用，禁止拼接 shell 字符串；停止实例仅走 adb emu kill 或控制口 quit，不会调用裸 pkill java。",
					},
				},
			},
		},
	}
}
