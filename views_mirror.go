package main

import (
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderMirrorView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Padding:    core.All(workspaceui.SpaceL),
					AlignItems: core.AlignCenter,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Width:    core.Pct(100),
							MaxWidth: core.Pt(760),
							Gap:      workspaceui.SpaceM,
						},
						Children: []core.Node{renderServeTab(cx, s, colors)},
					},
				},
			},
		},
	}
}

func renderServeTab(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	statusCard := core.Dynamic(func(cx *core.Scope) core.Node {
		running := s.serveRunning.Get()
		u := s.serveURL.Get()
		badgeText := s.t("已停止")
		badgeVar := ui.BadgeNeutral
		detail := s.t("通过 apksim 原生视频流（H.264 / VP9 / JPEG）与实时触控预览当前应用。")
		if running {
			badgeText = s.t("运行中")
			badgeVar = ui.BadgeSuccess
			detail = u
		}

		var actions []core.Node
		if !running {
			actions = append(actions,
				ui.Button{
					Text:    s.t("保存配置"),
					Icon:    lucide.Save,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					OnPress: s.saveServeConfig,
				},
				ui.Button{
					Text:    s.t("启动 apksim serve"),
					Icon:    lucide.Play,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonPrimary,
					OnPress: s.startServe,
				},
			)
		} else {
			actions = append(actions,
				ui.Button{
					Text:    s.t("打开画面"),
					Icon:    lucide.ExternalLink,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonPrimary,
					OnPress: s.openServeURL,
				},
				ui.Button{
					Text:    s.t("复制地址"),
					Icon:    lucide.Copy,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					OnPress: func() {
						cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(u)}}}})
						s.showNotice(ui.ToastSuccess, s.t("已复制服务地址"), u)
					},
				},
				ui.Button{
					Text:    s.t("保存配置"),
					Icon:    lucide.Save,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					OnPress: s.saveServeConfig,
				},
				ui.Button{
					Text:    s.t("停止服务"),
					Icon:    lucide.Square,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonDanger,
					OnPress: s.stopServe,
				},
			)
		}

		return core.View{
			Style: core.Style{
				Direction:    core.Row,
				Wrap:         core.Wrap,
				AlignItems:   core.AlignCenter,
				Gap:          workspaceui.SpaceM,
				Padding:      core.All(workspaceui.SpaceM),
				CornerRadius: ui.RadiusCard,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:          core.Pt(36),
						Height:         core.Pt(36),
						CornerRadius:   ui.RadiusControl,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
					},
					StyleFunc: func() core.Style {
						kit := workspaceui.ColorsOf(cx)
						return core.Style{Background: kit.Selected()}
					},
					Children: []core.Node{
						ui.Icon(lucide.Server, 18, colors.Accent),
					},
				},
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(180), Gap: 2},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
							Children: []core.Node{
								core.Text{Content: s.t("apksim serve 流媒体服务"), Style: ui.TypeHeading},
								ui.Badge{Text: badgeText, Variant: badgeVar},
							},
						},
						core.Text{Content: detail, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					},
				},
				core.View{
					Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
					Children: actions,
				},
			},
		}
	})

	configSection := ui.FormSection{
		Title:  s.t("流媒体参数"),
		Footer: s.t("修改后点击「保存配置」即可持久化，下次启动应用自动恢复；点击「启动 apksim serve」也会自动保存。"),
		Children: []core.Node{
			ui.FormRow{
				Icon:    lucide.Hash,
				Title:   s.t("监听端口 (--port)"),
				Control: compactInput(colors, s.t("监听端口"), "8765", s.servePort.Get, s.servePort.Set, 200),
			},
			ui.FormRow{
				Icon:  lucide.Film,
				Title: s.t("视频编码 (--codec)"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(200)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.serveCodec.Get,
							OnChange: s.serveCodec.Set,
							Options: []ui.Option[string]{
								{Value: "auto", Label: s.t("auto（自动协商）")},
								{Value: "h264", Label: "h264"},
								{Value: "vp9", Label: "vp9"},
								{Value: "jpeg", Label: "jpeg"},
							},
						},
					},
				},
			},
			ui.FormRow{
				Icon:    lucide.Gauge,
				Title:   s.t("码率 KBPS (--bitrate)"),
				Detail:  s.t("留空使用默认值"),
				Control: compactInput(colors, s.t("码率"), s.t("例如 4000"), s.serveBitrate.Get, s.serveBitrate.Set, 200),
			},
			ui.FormRow{
				Icon:    lucide.SlidersHorizontal,
				Title:   s.t("画质 Q (--quality)"),
				Detail:  s.t("留空使用默认值"),
				Control: compactInput(colors, s.t("画质"), s.t("例如 80"), s.serveQuality.Get, s.serveQuality.Set, 200),
			},
			ui.FormRow{
				Icon:  lucide.ScrollText,
				Title: s.t("允许 logcat (--allow-logcat)"),
				Control: ui.Switch{
					Label:    s.t("允许 logcat"),
					Checked:  s.serveAllowLogcat.Get,
					OnChange: s.serveAllowLogcat.Set,
				},
			},
		},
	}

	logSection := core.Dynamic(func(cx *core.Scope) core.Node {
		lines := s.serveLogs.Get()
		if len(lines) == 0 {
			return nil
		}
		joined := strings.Join(lines, "\n")
		return ui.FormSection{
			Title: s.t("服务日志"),
			Children: []core.Node{
				core.View{
					Style: core.Style{Padding: core.All(workspaceui.SpaceS), Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd},
							Children: []core.Node{
								ui.Button{
									Text:    s.t("复制日志"),
									Icon:    lucide.Copy,
									Size:    ui.SizeSmall,
									Variant: ui.ButtonSecondary,
									OnPress: func() {
										cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(joined)}}}})
										s.showNotice(ui.ToastSuccess, s.t("已复制服务日志"), "")
									},
								},
							},
						},
						core.Text{
							Content:    joined,
							Selectable: core.SelectableOn,
							Style:      ui.TypeCaption,
							StyleFunc:  ui.Colored(colors.Muted),
						},
					},
				},
			},
		}
	})

	return core.View{
		Style:    core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{statusCard, configSection, logSection},
	}
}

func renderAdbControlTab(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	keysSection := ui.FormSection{
		Title:  s.t("导航按键（作用于当前选中实例）"),
		Footer: s.t("无需重复选择实例；请在左侧实例列表中切换目标。"),
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					ui.Button{Text: s.t("返回"), Icon: lucide.ArrowLeft, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbKey(s.t("返回"), apksim.KeyCodeBack) }},
					ui.Button{Text: "Home", Icon: lucide.House, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbKey("Home", apksim.KeyCodeHome) }},
					ui.Button{Text: s.t("多任务"), Icon: lucide.Layers, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbKey(s.t("多任务"), apksim.KeyCodeAppSwitch) }},
					ui.Button{Text: s.t("电源键"), Icon: lucide.Power, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbKey(s.t("电源"), apksim.KeyCodePower) }},
				},
			},
		},
	}

	inputSection := ui.FormSection{
		Title: s.t("输入与跳转"),
		Children: []core.Node{
			ui.FormRow{
				Icon:  lucide.Type,
				Title: s.t("输入文本"),
				Control: workspaceui.Row(
					compactInput(colors, s.t("ADB 输入文本"), s.t("英文/数字（空格自动转义）"), s.adbText.Get, s.adbText.Set, 200),
					ui.Button{Text: s.t("发送"), Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: s.runAdbInputText},
				),
			},
			ui.FormRow{
				Icon:  lucide.Link,
				Title: s.t("打开链接"),
				Control: workspaceui.Row(
					compactInput(colors, "Deep Link URL", "https:// 或 scheme://", s.adbURL.Get, s.adbURL.Set, 200),
					ui.Button{Text: s.t("跳转"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: s.runAdbOpenURL},
				),
			},
		},
	}

	appSection := ui.FormSection{
		Title: s.t("应用与文件"),
		Children: []core.Node{
			ui.FormRow{
				Icon:  lucide.Upload,
				Title: s.t("推送文件到 /sdcard/"),
				Control: workspaceui.Row(
					compactInput(colors, s.t("本地文件路径"), "/path/to/file", s.adbLocalFile.Get, s.adbLocalFile.Set, 200),
					ui.Button{Text: s.t("推送"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: s.runAdbPushFile},
				),
			},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					ui.Button{Text: s.t("强停当前应用"), Icon: lucide.Square, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: s.runAdbForceStop},
					ui.Button{Text: s.t("清空应用数据"), Icon: lucide.Trash, Size: ui.SizeSmall, Variant: ui.ButtonDanger, OnPress: s.requestAdbClearData},
				},
			},
		},
	}

	shellSection := ui.FormSection{
		Title: s.t("ADB Shell（参数数组安全执行）"),
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					ui.Button{Text: s.t("系统版本"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbShellPreset(s.t("系统版本"), "getprop", "ro.build.version.release") }},
					ui.Button{Text: s.t("分辨率"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbShellPreset(s.t("分辨率"), "wm", "size") }},
					ui.Button{Text: s.t("第三方包"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbShellPreset(s.t("第三方包"), "pm", "list", "packages", "-3") }},
					ui.Button{Text: s.t("当前页面"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.runAdbShellPreset(s.t("当前页面"), "dumpsys", "activity", "top") }},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					core.Input{
						Label:       s.t("ADB Shell 命令"),
						Placeholder: s.t("例如 getprop ro.product.model"),
						Value:       s.adbShellCmd.Get,
						OnChange:    s.adbShellCmd.Set,
						OnSubmit:    func(string) { s.runAdbShellCustom() },
						Style: core.Style{
							FlexGrow:     1,
							FontSize:     13,
							Height:       core.Pt(ui.ButtonHeight),
							CornerRadius: ui.RadiusControl,
							BorderWidth:  1,
							Padding:      core.Symmetric(0, workspaceui.SpaceS),
						},
						StyleFunc: func() core.Style {
							return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
						},
					},
					ui.Button{Text: s.t("执行"), Icon: lucide.Terminal, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: s.runAdbShellCustom},
				},
			},
		},
	}

	outputCard := core.Dynamic(func(cx *core.Scope) core.Node {
		out := s.adbOutput.Get()
		if out == "" {
			return nil
		}
		return ui.FormSection{
			Title: s.t("最近输出"),
			Children: []core.Node{
				core.View{
					Style:    core.Style{Padding: core.All(workspaceui.SpaceS)},
					Children: []core.Node{core.Text{Content: out, Selectable: core.SelectableOn, Style: ui.TypeCaption}},
				},
			},
		}
	})

	return core.View{
		Style:    core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{keysSection, inputSection, appSection, shellSection, outputCard},
	}
}

