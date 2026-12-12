package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/luzov/kiichat/internal/api"
	"github.com/luzov/kiichat/internal/store"
)

// welcome is the empty state: one line of type, one next action.
func (a *App) welcome() {
	ui.Column().Style(
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(10),
		s.Padding(24),
	).Children(func() {
		ui.Text("从一句话开始").Style(s.FontSize(24), s.FontWeight(s.Medium), s.LetterSpacing(0.2))
		ui.Text(func() string {
			if len(a.providers.Get()) == 0 {
				return "先添加一个 OpenAI 兼容的接口，再回来写第一句话。"
			}
			return "Enter 发送，Shift+Enter 换行。输入框左下角可以切换模型与思考强度。"
		}).Style(s.MaxWidth(420), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		ui.Show(func() bool { return len(a.providers.Get()) == 0 }, func() {
			ghostButton("添加接口", func() {
				a.section.Set(sectionModels)
				a.showSettings()
			})
		})
	})
}

func (a *App) transcriptView() {
	transcriptRow := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.Align(s.Stretch),
	)
	transcriptRow.OnScroll(func(ui.ScrollEvent) bool {
		a.c.After(0, a.refreshScrollIndicator)
		return false
	})
	transcriptRow.Children(func() {
		a.transcript = ui.List(
			a.messages,
			func(message *store.Message) string { return message.ID },
			a.messageRow,
		).
			FollowEnd().
			FollowAnimation(ui.Smooth).
			RowStyle(s.Padding(8, 24)).
			Label("对话消息").
			Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
		a.transcript.Scrollbars(false)
		a.transcript.OnWidth(func(float32) {
			a.c.After(0, a.refreshScrollIndicator)
		})
		ui.Box().Style(s.Width(scrollRailWidth), s.Height(s.Fill), s.NoShrink(true)).Children(func() {
			ui.Show(a.scrollable, a.scrollRail)
		})
	})
}

const (
	scrollSegments  = 10
	scrollRailWidth = 30
)

// scrollRail is the message page's segmented scrollbar: short marks at the
// right edge, the active mark longer and darker. Each mark jumps to a share
// of the conversation.
func (a *App) scrollRail() {
	ui.Column().Style(
		s.Width(scrollRailWidth),
		s.Height(s.Fill),
		s.Padding(0, 8, 0, 0),
		s.Align(s.End),
		s.Justify(s.Center),
		s.Gap(5),
		s.NoShrink(true),
		s.Overflow(s.Clip),
	).Children(func() {
		for i := 0; i < scrollSegments; i++ {
			i := i
			ui.Button("").Style(
				s.Width(24),
				s.Height(10),
				s.Padding(0),
				s.Radius(4),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.Align(s.Center),
				s.Justify(s.End),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Transparent)),
				s.Pressed(s.Background(s.Transparent)),
			).Label(fmt.Sprintf("滚动到 %d%%", i*100/(scrollSegments-1))).
				OnClick(func() { a.scrollToSegment(i) }).
				OnHover(func(in bool) {
					if in {
						a.scrollHover.Set(i)
					} else if a.scrollHover.Peek() == i {
						a.scrollHover.Set(-1)
					}
				}).Children(func() {
				ui.Box().Style(
					s.Width(8+i%3*2),
					s.Height(2),
					s.Radius(999),
					s.Background(s.Palette.BorderStrong),
					s.Dynamic(func() s.Attr {
						switch {
						case a.scrollSegment.Get() == i:
							return s.Of(s.Width(22), s.Background(s.Palette.Text))
						case a.scrollHover.Get() == i:
							return s.Of(s.Width(16), s.Background(s.Palette.TextMuted))
						}
						return s.Attr{}
					}),
					ui.Animate(&ui.Transition{Size: true, Colors: true, Animation: motionFast}),
				)
			})
		}
	})
}

func (a *App) scrollToSegment(i int) {
	if a.transcript == nil || !a.transcript.Valid() {
		return
	}
	count := len(a.messages.Peek())
	if count <= 1 {
		return
	}
	target := int(float32(i)/float32(scrollSegments-1)*float32(count-1) + 0.5)
	if i == scrollSegments-1 {
		a.transcript.ScrollToEnd()
	} else {
		a.transcript.ScrollTo(target, s.Start)
	}
	a.scrollSegment.Set(i)
	a.c.After(0, a.refreshScrollIndicator)
}

// refreshScrollIndicator maps the visible message range to one of the rail's
// marks. It runs after scrolls, sends, and frames that change row heights.
func (a *App) refreshScrollIndicator() {
	if a.transcript == nil || !a.transcript.Valid() {
		a.scrollable.Set(false)
		return
	}
	count := len(a.messages.Peek())
	if count == 0 {
		a.scrollable.Set(false)
		a.scrollSegment.Set(0)
		return
	}
	viewHeight := a.transcript.Bounds().H
	contentHeight := a.transcript.ContentHeight()
	a.scrollable.Set(contentHeight > viewHeight+1)
	if count == 1 {
		a.scrollSegment.Set(scrollSegments - 1)
		return
	}
	segment := 0
	if a.transcript.AtEnd() {
		segment = scrollSegments - 1
	} else if first, last := a.transcript.Visible(); last >= count-1 {
		segment = scrollSegments - 1
	} else if first > 0 {
		segment = int(float32(first)/float32(count-1)*float32(scrollSegments-1) + 0.5)
	}
	if segment < 0 {
		segment = 0
	}
	if segment >= scrollSegments {
		segment = scrollSegments - 1
	}
	a.scrollSegment.Set(segment)
}

func (a *App) viewForMessage(message *store.Message) *messageView {
	if view, ok := a.views[message.ID]; ok {
		return view
	}
	return a.ensureView(message)
}

// messageRow is one turn in the reading column: a note on the right for the
// user, an open page of Markdown for the assistant.
func (a *App) messageRow(message *store.Message, _ ui.ListRow) {
	view := a.viewForMessage(message)
	isUser := message.Role == store.RoleUser
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(readerWidth),
			s.MinWidth(0),
			s.Gap(6),
			s.Padding(2, 0),
		).Children(func() {
			if isUser {
				a.userTurn(message, view)
			} else {
				a.assistantTurn(message, view)
			}
		})
	})
}

func (a *App) userTurn(message *store.Message, view *messageView) {
	editing := func() bool { return a.editing.Get() == message.ID }
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		ui.Column().Group().Style(s.MaxWidth(s.Percent(84)), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Show(editing, func() {
				a.editBox(message)
			}, func() {
				ui.Column().Style(
					s.Gap(0),
					s.Padding(9, 13),
					s.Radius(10),
					s.Background(s.Palette.SurfaceHover),
					s.BorderWidth(0, 0, 0, 2),
					s.BorderColor(s.Palette.Accent),
					s.When(func() bool { return strings.TrimSpace(view.errMsg.Get()) != "" }, s.BorderColor(s.Palette.Danger)),
				).Children(func() {
					markdown.View(view.text, &a.md)
				})
			})
			ui.Show(func() bool { return view.done.Get() && !editing() }, func() {
				ui.Row().Style(
					s.Gap(0),
					s.Justify(s.End),
					s.Opacity(0),
					s.GroupHover(s.Opacity(1)),
					s.GroupFocusWithin(s.Opacity(1)),
					fadeMotion,
				).Children(func() {
					textAction("复制", false, func() {
						a.c.WriteClipboard(view.text.Peek())
						a.c.Toast("已复制")
					})
					textAction("分支", false, func() { a.branchFrom(message) })
					textAction("编辑", false, func() { a.beginEdit(message) })
				})
			})
		})
	})
}

func (a *App) assistantTurn(message *store.Message, view *messageView) {
	failed := func() bool { return strings.TrimSpace(view.errMsg.Get()) != "" }
	editing := func() bool { return a.editing.Get() == message.ID }
	ui.Column().Group().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Children(func() {
		a.thinkingStrip(message, view)
		ui.Show(func() bool {
			return !view.done.Get() &&
				strings.TrimSpace(view.text.Get()) == "" &&
				strings.TrimSpace(view.thinking.Get()) == ""
		}, func() {
			ui.Row().Style(
				s.Width(s.Auto),
				s.AlignSelf(s.Start),
				s.Gap(8),
				s.Padding(8, 12),
				s.Radius(10),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Align(s.Center),
				ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionBase}),
				s.Enter(s.Opacity(0), s.Y(4)),
				s.Exit(s.Opacity(0), s.Y(4)),
			).Children(func() {
				ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
				ui.Text("正在等待回复…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Show(editing, func() {
			a.editBox(message)
		}, func() {
			markdown.Stream(view.text, view.done, &a.md)
		})
		ui.Show(failed, func() {
			ui.Row().Style(
				s.Gap(8),
				s.Padding(8, 10),
				s.Radius(8),
				s.Background(s.Palette.SurfacePressed),
				s.BorderWidth(0, 0, 0, 2),
				s.BorderColor(s.Palette.Danger),
				s.Align(s.Start),
			).Children(func() {
				ui.Text(view.errMsg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.Danger))
			})
		})
		ui.Show(view.stopped, func() {
			ui.Text("已停止生成").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool { return view.done.Get() && !editing() }, func() {
			ui.Row().Style(
				s.Gap(0),
				s.Opacity(0),
				s.GroupHover(s.Opacity(1)),
				s.GroupFocusWithin(s.Opacity(1)),
				fadeMotion,
			).Children(func() {
				textAction("复制", false, func() {
					a.c.WriteClipboard(view.text.Peek())
					a.c.Toast("已复制")
				})
				textAction("分支", false, func() { a.branchFrom(message) })
				ui.Show(failed, func() {
					textAction("重试", true, func() { a.retry(message) })
				}, func() {
					textAction("重新生成", false, func() { a.retry(message) })
				})
			})
		})
	})
}

// thinkingStrip stays a one-line disclosure until opened, so the answer always
// leads and the reasoning is an aside.
func (a *App) thinkingStrip(message *store.Message, view *messageView) {
	ui.Show(func() bool { return strings.TrimSpace(view.thinking.Get()) != "" }, func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Row().Style(
				s.Gap(4),
				s.Padding(1, 4),
				s.Radius(5),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				fadeMotion,
			).Label("思考过程").OnClick(func() {
				view.thinkOpen.Set(!view.thinkOpen.Peek())
			}).Children(func() {
				ui.Show(func() bool { return !view.done.Get() || view.thinkOpen.Get() }, func() {
					ui.Icon(iconChevronDown).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				}, func() {
					ui.Icon(iconChevronRight).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(func() string {
					text := strings.TrimSpace(view.thinking.Get())
					if !view.done.Get() {
						return "思考中…"
					}
					if view.thinkOpen.Get() {
						return "收起思考"
					}
					return fmt.Sprintf("思考 · %d 字", len([]rune(text)))
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			ui.Show(func() bool {
				return !view.done.Get() || view.thinkOpen.Get()
			}, func() {
				ui.ScrollView().Style(
					s.MaxHeight(200),
					s.MinHeight(0),
					s.Padding(8, 10),
					s.Radius(8),
					s.Background(s.Palette.SurfacePressed),
					s.BorderWidth(0, 0, 0, 2),
					s.BorderColor(s.Palette.BorderStrong),
					ui.Animate(&ui.Transition{Size: true, Opacity: true, Animation: motionBase}),
					s.Enter(s.Opacity(0), s.Collapse(true)),
					s.Exit(s.Opacity(0), s.Collapse(true)),
				).Children(func() {
					ui.Text(view.thinking).Selectable().Style(
						s.FontSize(12.5),
						s.TextColor(s.Palette.TextMuted),
					)
				})
			})
		})
	})
}

func (a *App) editBox(message *store.Message) {
	area := ui.TextArea(a.editDraft).
		Lines(2, 12).
		Placeholder("编辑消息…").
		Label("编辑消息")
	area.Style(
		s.Width(s.Fill),
		s.MinHeight(64),
		s.MaxHeight(240),
		s.Padding(8, 10),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.BorderStrong),
		s.Background(s.Palette.Surface),
	)
	area.Focus()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		ghostButton("取消", a.cancelEdit)
		ui.PrimaryButton("保存并重发").Style(s.Height(30), s.Padding(0, 14), s.FontSize(12), fadeMotion).OnClick(a.submitEdit)
	})
}

// --------------------------------------------------------------- composer

func (a *App) composerArea() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(8, windowMargin, 16, windowMargin),
		s.NoShrink(true),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(readerWidth),
			s.Gap(6),
			s.Padding(10, 12),
			s.Radius(14),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.FocusWithin(s.BorderColor(s.Palette.BorderStrong)),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 6, Color: s.RGBA(38, 35, 30, 0.05)}),
			ui.Animate(&ui.Transition{Colors: true, Animation: motionBase}),
		).Children(func() {
			area := ui.TextArea(a.draft).
				Lines(1, 8).
				Placeholder("写点什么…").
				OnTextKey(func(key ui.TextKey) bool {
					if key.Key == ui.KeyEnter && key.Mods == 0 {
						a.send()
						return true
					}
					return false
				})
			area.Label("消息")
			area.Style(
				s.Width(s.Fill),
				s.MinHeight(0),
				s.MaxHeight(200),
				s.Padding(2, 2),
				s.BorderWidth(0),
				s.Background(s.Transparent),
			)
			a.composerEl = area
			area.Focus()

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				a.modelPill()
				a.effortPill()
				ui.Spacer()
				ui.Text(func() string {
					if a.streaming.Get() {
						return "生成中…"
					}
					return "Enter 发送 · Shift+Enter 换行"
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Show(a.streaming, func() {
					a.stopButton()
				}, func() {
					a.sendButton()
				})
			})
		})
	})
}

func (a *App) modelPill() {
	pill := ui.Button("").Style(
		s.Height(26),
		s.Padding(0, 8),
		s.Gap(4),
		s.Radius(7),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		fadeMotion,
	).Label("选择模型").
		Tooltip(func() string {
			if provider := a.providerForCurrent(); provider != nil {
				return "选择模型 · " + provider.Name
			}
			return "选择模型"
		}).
		OnClick(a.togglePicker).
		Children(func() {
			ui.Text(func() string {
				a.sessions.Get()
				model := a.effectiveModel()
				if model == "" {
					model = "选择模型"
				}
				return model
			}).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(250), s.TextColor(s.Palette.Text))
			ui.Icon(iconChevrons).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		})
	ui.Popover(pill, a.pickerOpen, func(panel ui.Element) {
		a.modelPicker(panel)
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
}

func (a *App) effortPill() {
	pill := ui.Button("").Style(
		s.Height(26),
		s.Padding(0, 8),
		s.Gap(4),
		s.Radius(7),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		fadeMotion,
	).Label("选择思考强度").
		Tooltip(func() string {
			return "思考强度 · " + effortLabel(a.effectiveReasoning())
		}).
		OnClick(a.toggleEffort).
		Children(func() {
			ui.Icon(iconBrain).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(func() string {
				a.sessions.Get()
				return effortLabel(a.effectiveReasoning())
			}).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.Text))
			ui.Icon(iconChevrons).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		})
	ui.Popover(pill, a.effortOpen, func(panel ui.Element) {
		a.effortPicker(panel)
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
}

func effortLabel(effort store.ReasoningEffort) string {
	if effort.Valid() {
		return "思考 " + effort.Label()
	}
	return "思考 默认"
}

func (a *App) sendButton() {
	ui.Button("").Style(
		s.Width(30), s.Height(30), s.Padding(0), s.Radius(999),
		s.BorderWidth(0),
		s.Background(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Scale(0.94), s.Background(s.Palette.AccentPressed)),
		s.Align(s.Center), s.Justify(s.Center),
		pressMotion,
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionBase}),
		s.Enter(s.Opacity(0), s.Scale(0.9)),
		s.Exit(s.Opacity(0), s.Scale(0.9)),
	).Label("发送").Tooltip("发送").
		Disabled(func() bool { return strings.TrimSpace(a.draft.Get()) == "" }).
		OnClick(a.send).Children(func() {
		ui.Icon(iconArrowUp).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.AccentText))
	})
}

func (a *App) stopButton() {
	ui.Button("").Style(
		s.Width(30), s.Height(30), s.Padding(0), s.Radius(999),
		s.BorderWidth(0),
		s.Background(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Scale(0.94), s.Background(s.Palette.AccentPressed)),
		s.Align(s.Center), s.Justify(s.Center),
		pressMotion,
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionBase}),
		s.Enter(s.Opacity(0), s.Scale(0.9)),
		s.Exit(s.Opacity(0), s.Scale(0.9)),
	).Label("停止生成").Tooltip("停止生成").OnClick(a.cancelStream).Children(func() {
		ui.Icon(iconStop).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.AccentText))
	})
}

// ------------------------------------------------------------ model picker

type pickRow struct {
	ProviderID   string
	ProviderName string
	ModelID      string
	DisplayName  string
}

func (a *App) togglePicker() {
	if a.pickerOpen.Peek() {
		a.pickerOpen.Set(false)
		return
	}
	a.effortOpen.Set(false)
	a.pickerQuery.Set("")
	a.pickerOpen.Set(true)
	a.wait(16*time.Millisecond, func() {
		if a.pickerFocus != nil {
			a.pickerFocus.Focus()
		}
	})
}

func (a *App) toggleEffort() {
	if a.effortOpen.Peek() {
		a.effortOpen.Set(false)
		return
	}
	a.pickerOpen.Set(false)
	a.effortOpen.Set(true)
}

func (a *App) modelPicker(panel ui.Element) {
	panel.Style(
		s.Width(380),
		s.MaxWidth(s.Percent(92)),
		s.Padding(8),
		s.Radius(12),
		s.Gap(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.BorderStrong),
		overlayMotion,
		overlayEnter,
		overlayExit,
	)
	a.pickerModels()
}

func (a *App) sheetHeader(title string, close func()) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(2, 2)).Children(func() {
		ui.Text(title).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		a.iconButton("关闭", iconX, close)
	})
}

func (a *App) pickerModels() {
	a.sheetHeader("模型", func() { a.pickerOpen.Set(false) })
	search := ui.TextInput(a.pickerQuery).Placeholder("搜索模型或供应商")
	search.Label("搜索模型")
	search.Style(s.Height(30))
	a.pickerFocus = search
	ui.Show(func() bool { return len(a.pickerRows()) == 0 }, func() {
		ui.Column().Style(s.Gap(8), s.Padding(8, 6)).Children(func() {
			ui.Text(func() string {
				if len(a.providers.Get()) == 0 {
					return "还没有供应商。"
				}
				return "没有匹配的模型，或供应商还没有获取模型。"
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ghostButton("打开设置", func() {
				a.pickerOpen.Set(false)
				a.section.Set(sectionModels)
				a.showSettings()
			})
		})
	}, func() {
		ui.ScrollView().Style(s.MaxHeight(320), s.MinHeight(0), s.Padding(0, 1)).Children(func() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.For(a.pickerRows, func(row pickRow) string {
					return row.ProviderID + "\x00" + row.ModelID
				}, func(row pickRow) {
					current := func() bool {
						a.sessions.Get()
						return a.currentProviderID() == row.ProviderID && a.effectiveModel() == row.ModelID
					}
					display := row.DisplayName
					if display == "" {
						display = row.ModelID
					}
					ui.Row().Style(
						s.Gap(8), s.Padding(7, 8), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						s.When(current, s.Background(s.Palette.SurfaceHover)),
						fadeMotion,
					).Label("模型：" + row.ModelID + "（" + row.ProviderName + "）").
						OnClick(func() { a.pickModel(row.ProviderID, row.ModelID) }).
						Children(func() {
							ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(display).Style(s.FontSize(13), s.SingleLine(true))
								ui.Show(func() bool {
									return row.DisplayName != "" && row.DisplayName != row.ModelID
								}, func() {
									ui.Text(row.ModelID).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
								})
							})
							ui.Text(row.ProviderName).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(100))
							ui.Show(current, func() {
								ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(s.Palette.Accent))
							})
						})
				})
			})
		})
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(2, 2)).Children(func() {
		ui.Text(func() string {
			n := len(a.pickerRows())
			if n == 0 {
				return "选择后会同时切换供应商与模型"
			}
			return fmt.Sprintf("%d 个模型", n)
		}).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
		ui.Show(func() bool { return len(a.pickerRows()) > 0 }, func() {
			ghostButton("选择第一个", a.pickFirst)
		})
	})
}

func (a *App) effortPicker(panel ui.Element) {
	panel.Style(
		s.Width(280),
		s.MaxWidth(s.Percent(92)),
		s.Padding(8),
		s.Radius(12),
		s.Gap(6),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.BorderStrong),
		overlayMotion,
		overlayEnter,
		overlayExit,
	)
	a.sheetHeader("思考强度", func() { a.effortOpen.Set(false) })
	options := []struct {
		value store.ReasoningEffort
		label string
		desc  string
	}{
		{"", "默认", "不指定，由接口与模型决定"},
		{store.ReasoningLow, "低", store.ReasoningLow.Description()},
		{store.ReasoningMedium, "中", store.ReasoningMedium.Description()},
		{store.ReasoningHigh, "高", store.ReasoningHigh.Description()},
	}
	ui.Column().Style(s.Gap(1)).Children(func() {
		for _, option := range options {
			option := option
			selected := func() bool {
				a.sessions.Get()
				return a.effectiveReasoning() == option.value
			}
			ui.Row().Style(
				s.Gap(10), s.Padding(7, 9), s.Radius(7), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.When(selected, s.Background(s.Palette.SurfaceHover)),
				fadeMotion,
			).Label("思考强度：" + option.label).OnClick(func() {
				a.pickEffort(option.value)
			}).Children(func() {
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Text(option.label).Style(s.FontSize(13))
					ui.Text(option.desc).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
				ui.Show(selected, func() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(s.Palette.Accent))
				})
			})
		}
	})
}

func (a *App) currentProviderID() string {
	if provider := a.providerForCurrent(); provider != nil {
		return provider.ID
	}
	return ""
}

func (a *App) pickerRows() []pickRow {
	query := strings.ToLower(strings.TrimSpace(a.pickerQuery.Get()))
	providers := a.providers.Get()
	out := []pickRow{}
	for _, provider := range providers {
		for _, model := range provider.Models {
			haystack := strings.ToLower(model.ID + " " + model.DisplayName + " " + provider.Name)
			if query != "" && !strings.Contains(haystack, query) {
				continue
			}
			out = append(out, pickRow{
				ProviderID:   provider.ID,
				ProviderName: provider.Name,
				ModelID:      model.ID,
				DisplayName:  model.DisplayName,
			})
		}
	}
	return out
}

func (a *App) pickFirst() {
	rows := a.pickerRows()
	if len(rows) == 0 {
		return
	}
	a.pickModel(rows[0].ProviderID, rows[0].ModelID)
}

func (a *App) pickModel(providerID, modelID string) {
	session := a.currentSession()
	if session == nil {
		return
	}
	session.ProviderID = providerID
	session.Model = modelID
	a.pickerOpen.Set(false)
	a.refreshSessions()
	a.persist()
	a.focusComposer()
}

func (a *App) pickEffort(effort store.ReasoningEffort) {
	session := a.currentSession()
	if session == nil {
		return
	}
	session.Reasoning = effort
	a.effortOpen.Set(false)
	a.refreshSessions()
	a.persist()
	a.focusComposer()
}

// ---------------------------------------------------------------- sending

func (a *App) send() {
	if a.streaming.Peek() {
		return
	}
	text := strings.TrimSpace(a.draft.Peek())
	if text == "" {
		return
	}
	session := a.currentSession()
	if session == nil {
		return
	}
	provider := a.providerForCurrent()
	if provider == nil {
		a.notice.Set("还没有可用的供应商，请先打开设置添加一个。")
		return
	}
	model := a.st.ModelFor(session.ID)
	if model == "" {
		a.notice.Set(fmt.Sprintf("供应商「%s」还没有模型列表，请到设置里获取模型。", provider.Name))
		return
	}
	if session.Title == store.DefaultTitle {
		session.Title = store.TitleFrom(text)
	}
	userMessage := store.NewMessage(store.RoleUser, text)
	a.ensureView(userMessage)
	reply := store.NewMessage(store.RoleAssistant, "")
	view := a.newReplyView(reply)
	session.Messages = append(session.Messages, userMessage, reply)
	a.messages.Set(append([]*store.Message(nil), session.Messages...))
	a.draft.Set("")
	a.notice.Set("")
	a.refreshSessions()
	a.persist()
	a.jumpTranscriptToEnd()
	a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
	a.startStream(session, reply, view, session.RequestMessages(), provider, model)
}

func (a *App) startStream(session *store.Session, message *store.Message, view *messageView, messages []store.ChatMessage, provider *store.Provider, model string) {
	session.UpdatedAt = time.Now().Unix()
	a.refreshSessions()
	ctx, cancel := context.WithCancel(context.Background())
	a.streamSeq++
	run := &streamRun{
		id:      a.streamSeq,
		session: session,
		message: message,
		view:    view,
		cancel:  cancel,
	}
	a.stream = run
	a.streaming.Set(true)
	var outputCap uint32
	if info := provider.ModelByID(model); info != nil {
		outputCap = info.MaxTokens
	}
	request := api.ChatRequest{
		BaseURL:      provider.BaseURL,
		APIKey:       provider.APIKeyPlain(),
		API:          provider.API,
		Model:        model,
		Messages:     messages,
		OutputCap:    outputCap,
		SystemPrompt: a.st.SystemPrompt,
		Temperature:  a.st.Temperature,
		Reasoning:    session.Reasoning,
		Proxy:        a.st.Proxy,
	}
	go func() {
		api.Stream(ctx, request, func(event api.Event) {
			a.c.Post(func() { a.onStreamEvent(run.id, event) })
		})
	}()
}

func (a *App) onStreamEvent(id uint64, event api.Event) {
	if a.stream == nil || a.stream.id != id {
		return
	}
	switch event.Kind {
	case api.EventDelta:
		a.stream.content.WriteString(event.Text)
		a.stream.view.text.Set(a.stream.content.String())
		a.followTranscript()
	case api.EventThinking:
		a.stream.think.WriteString(event.Text)
		a.stream.view.thinking.Set(a.stream.think.String())
		a.followTranscript()
	case api.EventDone:
		a.finishStream("")
	case api.EventError:
		a.finishStream(event.Text)
	}
}

func (a *App) finishStream(errText string) {
	run := a.stream
	if run == nil {
		return
	}
	a.stream = nil
	a.streaming.Set(false)
	run.view.done.Set(true)
	run.view.thinkOpen.Set(false)
	content := run.content.String()
	thinking := run.think.String()
	run.message.Content = content
	run.message.Thinking = thinking
	run.message.Stopped = false
	if errText != "" {
		run.message.Error = errText
		run.view.errMsg.Set(errText)
	} else if strings.TrimSpace(content) == "" {
		message := "接口没有返回内容。"
		run.message.Error = message
		run.view.errMsg.Set(message)
	}
	a.persist()
	a.followTranscript()
}

func (a *App) cancelStream() {
	run := a.stream
	if run == nil {
		return
	}
	a.stream = nil
	run.cancel()
	a.streaming.Set(false)
	run.view.done.Set(true)
	run.view.thinkOpen.Set(false)
	run.message.Content = run.content.String()
	run.message.Thinking = run.think.String()
	run.message.Stopped = true
	run.view.stopped.Set(true)
	a.persist()
	a.followTranscript()
}

// retry drops a failed reply and everything after it, then asks again.
func (a *App) retry(message *store.Message) {
	if a.streaming.Peek() {
		a.notice.Set("请等待当前回复结束，或先停止生成。")
		return
	}
	session := a.currentSession()
	if session == nil {
		return
	}
	index := a.messageIndex(session, message.ID)
	if index < 0 || message.Role != store.RoleAssistant {
		return
	}
	provider := a.providerForCurrent()
	if provider == nil {
		a.notice.Set("还没有可用的供应商，请先打开设置添加一个。")
		return
	}
	model := a.st.ModelFor(session.ID)
	if model == "" {
		a.notice.Set(fmt.Sprintf("供应商「%s」还没有模型列表，请到设置里获取模型。", provider.Name))
		return
	}
	session.Messages = session.Messages[:index]
	reply := store.NewMessage(store.RoleAssistant, "")
	view := a.newReplyView(reply)
	session.Messages = append(session.Messages, reply)
	a.messages.Set(append([]*store.Message(nil), session.Messages...))
	a.persist()
	a.jumpTranscriptToEnd()
	a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
	a.startStream(session, reply, view, session.RequestMessages(), provider, model)
}

func (a *App) beginEdit(message *store.Message) {
	if a.streaming.Peek() {
		a.notice.Set("请等待当前回复结束，或先停止生成。")
		return
	}
	if message.Role != store.RoleUser {
		return
	}
	a.editDraft.Set(message.Content)
	a.editing.Set(message.ID)
}

func (a *App) cancelEdit() {
	a.editing.Set("")
}

func (a *App) submitEdit() {
	if a.streaming.Peek() {
		a.notice.Set("请等待当前回复结束，或先停止生成。")
		return
	}
	id := a.editing.Peek()
	if id == "" {
		return
	}
	text := strings.TrimSpace(a.editDraft.Peek())
	if text == "" {
		a.notice.Set("消息内容不能为空。")
		return
	}
	session := a.currentSession()
	if session == nil {
		return
	}
	index := a.messageIndex(session, id)
	if index < 0 {
		return
	}
	provider := a.providerForCurrent()
	if provider == nil {
		a.notice.Set("还没有可用的供应商，请先打开设置添加一个。")
		return
	}
	model := a.st.ModelFor(session.ID)
	if model == "" {
		a.notice.Set(fmt.Sprintf("供应商「%s」还没有模型列表，请到设置里获取模型。", provider.Name))
		return
	}
	edited := session.Messages[index]
	edited.Content = text
	edited.Error = ""
	edited.Thinking = ""
	edited.Stopped = false
	if view, ok := a.views[edited.ID]; ok {
		view.text.Set(text)
		view.thinking.Set("")
		view.errMsg.Set("")
		view.stopped.Set(false)
		view.done.Set(true)
	}
	session.Messages = session.Messages[:index+1]
	reply := store.NewMessage(store.RoleAssistant, "")
	view := a.newReplyView(reply)
	session.Messages = append(session.Messages, reply)
	a.editing.Set("")
	a.messages.Set(append([]*store.Message(nil), session.Messages...))
	a.persist()
	a.jumpTranscriptToEnd()
	a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
	a.startStream(session, reply, view, session.RequestMessages(), provider, model)
}

// branchFrom copies the conversation through one message into a new session.
func (a *App) branchFrom(message *store.Message) {
	a.cancelStream()
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	session := a.currentSession()
	if session == nil {
		return
	}
	index := a.messageIndex(session, message.ID)
	if index < 0 {
		return
	}
	branch := store.NewSession()
	branch.Title = session.Title + " - 分支"
	branch.ProviderID = session.ProviderID
	branch.Model = session.Model
	branch.Reasoning = session.Reasoning
	branch.Messages = make([]*store.Message, 0, index+1)
	for _, original := range session.Messages[:index+1] {
		copy := &store.Message{
			ID:       store.NewID(),
			Role:     original.Role,
			Content:  original.Content,
			Thinking: original.Thinking,
			Error:    original.Error,
			Stopped:  original.Stopped,
		}
		branch.Messages = append(branch.Messages, copy)
		a.ensureView(copy)
	}
	at := 0
	for i, candidate := range a.st.Sessions {
		if candidate.ID == session.ID {
			at = i
			break
		}
	}
	a.st.Sessions = append(a.st.Sessions[:at], append([]*store.Session{branch}, a.st.Sessions[at:]...)...)
	a.current.Set(branch.ID)
	a.messages.Set(append([]*store.Message(nil), branch.Messages...))
	a.refreshSessions()
	a.persist()
	a.jumpTranscriptToEnd()
	a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
	a.focusComposer()
}

func (a *App) jumpTranscriptToEnd() {
	if a.transcript == nil || !a.transcript.Valid() {
		return
	}
	a.transcript.ScrollToEnd()
	a.scrollSegment.Set(scrollSegments - 1)
	a.c.After(0, a.refreshScrollIndicator)
}

// followTranscript keeps the end in view while a reply grows, but only when
// the reader is already at the end; scrolling up to read is left alone.
func (a *App) followTranscript() {
	if a.transcript == nil || !a.transcript.Valid() {
		return
	}
	count := len(a.messages.Peek())
	if count == 0 {
		return
	}
	if _, last := a.transcript.Visible(); last >= count-1 {
		a.transcript.ScrollTo(count-1, s.End)
	}
	a.c.After(0, a.refreshScrollIndicator)
}

func (a *App) messageIndex(session *store.Session, id string) int {
	for i, message := range session.Messages {
		if message.ID == id {
			return i
		}
	}
	return -1
}
