package app

import (
	"fmt"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/luzov/kiichat/internal/store"
)

const (
	groupToday     = "today"
	groupYesterday = "yesterday"
	groupWeek      = "week"
	groupMonth     = "month"
	groupOlder     = "older"
)

var sidebarGroups = []struct {
	key   string
	label string
}{
	{groupToday, "今天"},
	{groupYesterday, "昨天"},
	{groupWeek, "过去 7 天"},
	{groupMonth, "过去 30 天"},
	{groupOlder, "更早"},
}

// sidebar is the history rail: a new-chat pill, conversations grouped by
// their last message, each group an accordion, and settings at the foot.
func (a *App) sidebar() {
	ui.Column().Style(
		s.Width(248),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
		ui.Animate(&ui.Transition{Size: true, Opacity: true, Animation: motionBase}),
		s.Enter(s.Opacity(0), s.Collapse(true)),
		s.Exit(s.Opacity(0), s.Collapse(true)),
	).Children(func() {
		ui.Column().Style(s.Padding(12, 10, 4, 10), s.Gap(8), s.NoShrink(true)).Children(func() {
			a.sidebarNewButton()
			ui.Text("对话").Style(
				s.FontSize(11),
				s.FontWeight(s.Medium),
				s.TextColor(s.Palette.TextMuted),
				s.LetterSpacing(0.4),
				s.Padding(3, 4, 0, 4),
			)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 6)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for _, group := range sidebarGroups {
					a.sidebarGroup(group.key, group.label)
				}
			})
		})
		a.sidebarFooter()
	})
}

func (a *App) sidebarNewButton() {
	ui.Button("").Style(
		s.Width(s.Fill),
		s.Height(36),
		s.Radius(999),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		fadeMotion,
	).Label("侧边栏新建对话").OnClick(a.newSession).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(6),
		).Children(func() {
			ui.Icon(iconPlus).Style(s.Width(13), s.Height(13))
			ui.Text("新建对话").Style(s.FontSize(13), s.FontWeight(s.Medium))
		})
	})
}

func (a *App) sidebarFooter() {
	ui.Column().Style(
		s.Padding(8, 10, 10, 10),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	).Children(func() {
		ui.Button("").Style(
			s.Width(s.Fill),
			s.Height(34),
			s.Padding(0, 8),
			s.Radius(8),
			s.BorderWidth(0),
			s.Background(s.Transparent),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			fadeMotion,
		).Label("打开设置").OnClick(a.showSettings).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconSettings).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
				ui.Text("设置").Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (a *App) sidebarGroup(key, label string) {
	count := func() int { return len(a.sessionsInGroup(key)) }
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.Row().Style(
			s.Height(26),
			s.Padding(0, 6),
			s.Radius(6),
			s.Gap(5),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			fadeMotion,
		).Label("侧边栏分组：" + label).OnClick(func() {
			open := a.groupOpen[key]
			open.Set(!open.Peek())
		}).Children(func() {
			ui.Icon(iconChevronDown).Style(
				s.Width(11),
				s.Height(11),
				s.TextColor(s.Palette.TextMuted),
				s.Dynamic(func() s.Attr {
					if a.groupOpen[key].Get() {
						return s.Rotate(0)
					}
					return s.Rotate(-90)
				}),
				ui.Animate(&ui.Transition{Pose: true, Animation: motionFast}),
			)
			ui.Text(label).Style(
				s.FontSize(11),
				s.FontWeight(s.Medium),
				s.TextColor(s.Palette.TextMuted),
				s.Grow(1),
			)
			ui.Text(func() string { return fmt.Sprintf("%d", count()) }).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(a.groupOpen[key], func() {
			ui.Column().Style(
				s.Gap(1),
				s.Padding(0, 0, 4, 0),
				ui.Animate(&ui.Transition{Size: true, Opacity: true, Animation: motionBase}),
				s.Enter(s.Opacity(0), s.Collapse(true)),
				s.Exit(s.Opacity(0), s.Collapse(true)),
			).Children(func() {
				ui.For(func() []*store.Session {
					return a.sessionsInGroup(key)
				}, func(session *store.Session) string {
					return session.ID + "\x00" + session.Title
				}, func(session *store.Session) {
					a.sidebarRow(session)
				})
			})
		})
	})
}

func (a *App) sidebarRow(session *store.Session) {
	ui.Show(func() bool { return a.renaming.Get() == session.ID }, func() {
		a.sidebarRename(session)
	}, func() {
		a.sidebarSession(session)
	})
}

func (a *App) sidebarRename(session *store.Session) {
	ui.Row().Style(
		s.Height(34),
		s.Padding(0, 4),
		s.Gap(2),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.BorderStrong),
		s.Background(s.Palette.Surface),
	).Children(func() {
		input := ui.TextInput(a.renameDraft).
			OnSubmit(a.submitRename).
			Label("会话名称")
		input.Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(28),
			s.Padding(0, 6),
			s.BorderWidth(0),
			s.Background(s.Transparent),
		)
		input.Focus()
		ui.Button("").Style(
			s.Width(22), s.Height(22), s.Padding(0), s.Radius(6),
			s.Background(s.Transparent), s.BorderWidth(0),
			s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			fadeMotion,
		).Label("保存名称").Tooltip("保存名称").OnClick(a.submitRename).Children(func() {
			ui.Icon(iconCheck).Style(s.Width(12), s.Height(12))
		})
		ui.Button("").Style(
			s.Width(22), s.Height(22), s.Padding(0), s.Radius(6),
			s.Background(s.Transparent), s.BorderWidth(0),
			s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			fadeMotion,
		).Label("取消重命名").Tooltip("取消重命名").OnClick(a.cancelRename).Children(func() {
			ui.Icon(iconX).Style(s.Width(12), s.Height(12))
		})
	})
}

func (a *App) sidebarSession(session *store.Session) {
	active := func() bool { return a.current.Get() == session.ID }
	ui.Row().Group().Style(
		s.Height(34),
		s.Padding(0, 6, 0, 7),
		s.Radius(8),
		s.Gap(4),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.When(active, s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Accent)),
	).Label("侧边栏会话：" + session.Title).OnClick(func() {
		a.selectSession(session.ID)
	}).ContextMenu(func(m *ui.Menu) {
		m.Item("重命名会话").OnClick(func() { a.beginRename(session) })
		m.Separator()
		m.Item("删除会话").OnClick(func() { a.requestDeleteSession(session.ID) })
	}).Children(func() {
		ui.Text(session.Title).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.FontSize(12.5),
		)
		ui.Row().Style(
			s.Opacity(0),
			s.GroupHover(s.Opacity(1)),
			s.GroupFocusWithin(s.Opacity(1)),
			fadeMotion,
		).Children(func() {
			ui.Button("").Style(
				s.Width(18), s.Height(18), s.Padding(0), s.Radius(999),
				s.Background(s.Transparent), s.BorderWidth(0),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(s.Palette.SurfacePressed)),
			).Label("关闭侧边栏会话：" + session.Title).Tooltip("关闭会话").
				OnClick(func() { a.closeSession(session.ID) }).Children(func() {
				ui.Icon(iconX).Style(s.Width(10), s.Height(10))
			})
		})
	})
}

func (a *App) sessionsInGroup(key string) []*store.Session {
	now := time.Now()
	sessions := make([]*store.Session, 0, 4)
	for _, session := range a.sessions.Get() {
		if sessionGroupOf(session.UpdatedAt, now) == key {
			sessions = append(sessions, session)
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt > sessions[j].UpdatedAt
	})
	return sessions
}

func sessionGroupOf(updated int64, now time.Time) string {
	if updated <= 0 {
		return groupOlder
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	t := time.Unix(updated, 0).In(now.Location())
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !day.Before(today):
		return groupToday
	case !day.Before(today.AddDate(0, 0, -1)):
		return groupYesterday
	case !day.Before(today.AddDate(0, 0, -7)):
		return groupWeek
	case !day.Before(today.AddDate(0, 0, -30)):
		return groupMonth
	default:
		return groupOlder
	}
}

func (a *App) toggleSidebar() {
	open := !a.sidebarOpen.Peek()
	a.sidebarOpen.Set(open)
	a.st.SidebarCollapsed = !open
	a.persist()
}
