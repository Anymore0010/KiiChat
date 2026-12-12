// Package app is KiiChat's window: a grouped history sidebar, one reading
// column with a strip of recent conversations above it, and a composer at its
// foot.
//
// All durable state is in store.Store. The elements follow signals: a streamed
// token only wakes the Markdown view that shows it, not the list around it.
package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/luzov/kiichat/internal/store"
)

const (
	// readerWidth is the widest the transcript and composer grow. The rest of
	// the window is quiet margin.
	readerWidth = 720
	// windowMargin is the room kept between the reading column and the edge.
	windowMargin = 24
)

// section names the settings page shown in the sheet.
const (
	sectionAppearance = "appearance"
	sectionNetwork    = "network"
	sectionChat       = "chat"
	sectionModels     = "models"
)

// messageView is the live half of a stored message: the text a Markdown view
// follows while it streams, and the state the actions row reads.
type messageView struct {
	text      *ui.Signal[string]
	thinking  *ui.Signal[string]
	done      *ui.Signal[bool]
	errMsg    *ui.Signal[string]
	stopped   *ui.Signal[bool]
	thinkOpen *ui.Signal[bool]
}

// streamRun is one in-flight completion. Its id makes late events from a
// cancelled worker harmless.
type streamRun struct {
	id      uint64
	session *store.Session
	message *store.Message
	view    *messageView
	cancel  func()
	content strings.Builder
	think   strings.Builder
}

// App is the single window's state and the signals its elements follow.
type App struct {
	c   *ui.Context
	win *mygo.Window
	st  *store.Store

	section      *ui.Signal[string]
	themeName    *ui.Signal[string]
	dark         *ui.Signal[bool]
	notice       *ui.Signal[string]
	settingsOpen *ui.Signal[bool]
	sidebarOpen  *ui.Signal[bool]
	groupOpen    map[string]*ui.Signal[bool]

	sessions         *ui.Signal[[]*store.Session]
	current          *ui.Signal[string]
	hoveredSession   *ui.Signal[string]
	messages         *ui.Signal[[]*store.Message]
	providers        *ui.Signal[[]*store.Provider]
	selectedProvider *ui.Signal[string]

	draft      *ui.Signal[string]
	streaming  *ui.Signal[bool]
	composerEl *ui.TextAreaElement
	transcript *ui.ListElement[*store.Message, string]

	views map[string]*messageView

	pickerOpen  *ui.Signal[bool]
	effortOpen  *ui.Signal[bool]
	pickerQuery *ui.Signal[string]
	pickerFocus *ui.TextInputElement

	paletteOpen  *ui.Signal[bool]
	paletteQuery *ui.Signal[string]
	paletteFocus *ui.TextInputElement

	renaming    *ui.Signal[string]
	renameDraft *ui.Signal[string]
	editing     *ui.Signal[string]
	editDraft   *ui.Signal[string]

	systemDraft      *ui.Signal[string]
	temperatureDraft *ui.Signal[string]
	paramsStatus     *ui.Signal[string]

	proxyMode  *ui.Signal[string]
	proxyDraft *ui.Signal[string]

	epID        string
	epSelected  *ui.Signal[string]
	epName      *ui.Signal[string]
	epBase      *ui.Signal[string]
	epKey       *ui.Signal[string]
	epAPI       *ui.Signal[string]
	epStatus    *ui.Signal[string]
	epFetching  *ui.Signal[bool]
	epDetecting *ui.Signal[bool]
	epModels    *ui.Signal[[]store.ModelInfo]
	catOpen     *ui.Signal[bool]
	catQuery    *ui.Signal[string]
	catModels   *ui.Signal[[]store.ModelInfo]
	catPicked   *ui.Signal[[]string]
	showKey     *ui.Signal[bool]

	confirmSession   *ui.Signal[bool]
	pendingSessionID string
	confirmProvider  *ui.Signal[bool]
	pendingProvider  string

	stream    *streamRun
	streamSeq uint64
	md        markdown.Options
	// savePath overrides the user's config path in tests.
	savePath string
}

// New loads the store and prepares the signals the window will show.
func New() *App {
	st, warning := store.Load()
	a := newApp(st)
	if warning != "" {
		a.notice.Set(warning)
	}
	return a
}

// newApp prepares the app for a store, without touching the user's config.
func newApp(st store.Store) *App {
	st.EnsureSession()
	a := &App{
		st:           &st,
		views:        map[string]*messageView{},
		section:      ui.NewSignal(sectionModels),
		themeName:    ui.NewSignal(string(st.Theme)),
		dark:         ui.NewSignal(st.Dark),
		notice:       ui.NewSignal(""),
		settingsOpen: ui.NewSignal(false),
		sidebarOpen:  ui.NewSignal(!st.SidebarCollapsed),
		groupOpen: map[string]*ui.Signal[bool]{
			groupToday:     ui.NewSignal(true),
			groupYesterday: ui.NewSignal(true),
			groupWeek:      ui.NewSignal(true),
			groupMonth:     ui.NewSignal(true),
			groupOlder:     ui.NewSignal(true),
		},

		sessions:         ui.NewSignalFunc(st.Sessions, nil),
		current:          ui.NewSignal(st.Sessions[0].ID),
		hoveredSession:   ui.NewSignal(""),
		messages:         ui.NewSignalFunc(st.Sessions[0].Messages, nil),
		providers:        ui.NewSignalFunc(st.Providers, nil),
		selectedProvider: ui.NewSignal(st.SelectedProvider),

		draft:     ui.NewSignal(""),
		streaming: ui.NewSignal(false),

		pickerOpen:  ui.NewSignal(false),
		effortOpen:  ui.NewSignal(false),
		pickerQuery: ui.NewSignal(""),

		paletteOpen:  ui.NewSignal(false),
		paletteQuery: ui.NewSignal(""),

		renaming:    ui.NewSignal(""),
		renameDraft: ui.NewSignal(""),
		editing:     ui.NewSignal(""),
		editDraft:   ui.NewSignal(""),

		systemDraft:      ui.NewSignal(st.SystemPrompt),
		temperatureDraft: ui.NewSignal(temperatureText(st.Temperature)),
		paramsStatus:     ui.NewSignal(""),

		proxyMode:  ui.NewSignal(string(st.Proxy.Mode)),
		proxyDraft: ui.NewSignal(st.Proxy.URL),

		epSelected:  ui.NewSignal(""),
		epName:      ui.NewSignal(""),
		epBase:      ui.NewSignal(""),
		epKey:       ui.NewSignal(""),
		epAPI:       ui.NewSignal(string(store.APIOpenAIChat)),
		epStatus:    ui.NewSignal(""),
		epFetching:  ui.NewSignal(false),
		epDetecting: ui.NewSignal(false),
		epModels:    ui.NewSignalFunc([]store.ModelInfo{}, nil),

		catOpen:   ui.NewSignal(false),
		catQuery:  ui.NewSignal(""),
		catModels: ui.NewSignalFunc([]store.ModelInfo{}, nil),
		catPicked: ui.NewSignalFunc([]string{}, nil),
		showKey:   ui.NewSignal(false),

		confirmSession:  ui.NewSignal(false),
		confirmProvider: ui.NewSignal(false),

		md: markdown.Options{
			PreserveLineBreaks: true,
			WrapCode:           true,
		},
	}
	for _, session := range st.Sessions {
		for _, message := range session.Messages {
			a.ensureView(message)
		}
	}
	return a
}

// SetWindow keeps the window for second-instance activation.
func (a *App) SetWindow(win *mygo.Window) { a.win = win }

// Focus brings the running instance to the front.
func (a *App) Focus() {
	if a.win != nil {
		a.win.Restore()
		a.win.Focus()
	}
}

// View makes the window's elements. It runs once as the window opens.
func (a *App) View() {
	a.c = ui.Current()
	a.c.SetTheme(themeFor(store.Theme(a.themeName.Peek()), a.dark.Peek()))
	t := markdown.DefaultTheme(ui.Untrack(a.c.Theme))
	t.FontSize = 15
	t.LineHeight = 1.65
	t.CodeBlockBackground = s.Palette.SurfacePressed
	t.CodeBlockBorder = s.Palette.Border
	a.md.Theme = t
	a.shell()
}

func (a *App) shell() {
	ui.Column().Style(styleShell, s.Overflow(s.Clip)).Children(func() {
		a.titleBar()
		ui.Row().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.MinHeight(0),
			s.Align(s.Stretch),
		).Children(func() {
			ui.Show(a.sidebarOpen, a.sidebar)
			a.main()
		})
		a.settingsSheet()
		a.palette()
		a.confirmDialogs()
		ui.Shortcut(ui.Cmd, ui.KeyK, a.openPalette)
		ui.Shortcut(ui.Cmd, ui.KeyN, func() {
			a.settingsOpen.Set(false)
			a.newSession()
		})
	})
}

// ---------------------------------------------------------------- chrome

func (a *App) titleBar() {
	bar := a.c.TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		height := b.Height
		if height < 40 {
			height = 40
		}
		return s.Of(
			s.Height(height),
			s.Padding(0, b.Right+10, 0, b.Left+20),
			s.Background(s.Palette.Background),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Gap(4),
			s.NoShrink(true),
		)
	})).Children(func() {
		ui.Image(appIcon).Style(s.Width(19), s.Height(19), s.NoShrink(true))
		ui.Text("KiiChat").Style(
			s.FontSize(14),
			s.FontWeight(s.Semibold),
			s.LetterSpacing(0.3),
			s.Padding(0, 2, 0, 0),
			s.NoShrink(true),
		)
		ui.Spacer()
		ui.Show(a.sidebarOpen, func() {
			a.iconButton("折叠侧边栏", iconPanelClose, a.toggleSidebar)
		}, func() {
			a.iconButton("展开侧边栏", iconPanelOpen, a.toggleSidebar)
		})
		a.iconButton("新建对话", iconPlus, func() { a.newSession() })
		a.iconButton("搜索", iconSearch, a.openPalette)
		ui.Show(a.dark, func() {
			a.iconButton("切换到浅色", iconSun, a.toggleTheme)
		}, func() {
			a.iconButton("切换到深色", iconMoon, a.toggleTheme)
		})
		a.iconButton("设置", iconSettings, a.showSettings)
	})
}

func (a *App) main() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.sessionStrip()
		a.noticeBar()
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(a.messages.Get()) == 0 }, a.welcome, a.transcriptView)
		})
		a.composerArea()
	})
}

// sessionStrip is the only navigation: recent conversations in a horizontal
// deck, plus a new-conversation capsule. It replaces the old sidebar.
func (a *App) sessionStrip() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Justify(s.Center),
		s.Padding(10, windowMargin, 2, windowMargin),
		s.Background(s.Palette.Background),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.MaxWidth(readerWidth),
			s.Overflow(s.ScrollX),
			s.Gap(6),
			s.Align(s.Center),
		).Scrollbars(false).Children(func() {
			ui.For(a.sessions, func(session *store.Session) string {
				return session.ID + "\x00" + session.Title
			}, func(session *store.Session) {
				ui.Show(func() bool { return a.renaming.Get() == session.ID }, func() {
					a.renameCapsule(session)
				}, func() {
					a.sessionCapsule(session)
				})
			})
			a.newCapsule()
		})
	})
}

func (a *App) sessionCapsule(session *store.Session) {
	active := func() bool { return a.current.Get() == session.ID }
	ui.Row().Group().Style(
		s.Height(28),
		s.Padding(0, 8, 0, 10),
		s.Gap(0),
		s.Radius(999),
		s.BorderWidth(1),
		s.Background(s.Transparent),
		s.BorderColor(s.Palette.Border),
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.BorderColor(s.Palette.BorderStrong)),
		s.When(active, s.Background(s.Palette.Surface), s.BorderColor(s.Palette.BorderStrong), s.TextColor(s.Palette.Text)),
		s.MaxWidth(func() s.Length {
			width, _ := a.tabWidths(session.ID)
			return width
		}),
		tabMotion,
		s.Enter(s.Opacity(0), s.Scale(0.96)),
		s.Exit(s.Opacity(0), s.Scale(0.96), s.Collapse(true)),
	).OnHover(func(in bool) {
		if in {
			a.hoveredSession.Set(session.ID)
		} else if a.hoveredSession.Peek() == session.ID {
			a.hoveredSession.Set("")
		}
	}).ContextMenu(func(m *ui.Menu) {
		m.Item("重命名会话").OnClick(func() { a.beginRename(session) })
		m.Separator()
		m.Item("删除会话").OnClick(func() { a.requestDeleteSession(session.ID) })
	}).Children(func() {
		ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), s.NoShrink(true)).
			Label("会话：" + session.Title).
			OnClick(func() { a.selectSession(session.ID) }).Children(func() {
			ui.Show(active, func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(s.Palette.Accent))
			})
			ui.Text(session.Title).Style(s.SingleLine(true), s.MinWidth(0), s.NoShrink(true), s.MaxWidth(func() s.Length {
				_, width := a.tabWidths(session.ID)
				return width
			}))
		})
		// At rest the wrapper is 0 wide, so the capsule ends exactly at the
		// title; hovering or focusing it grows the wrapper and reveals the ×.
		ui.Row().Style(
			s.Width(0),
			s.Height(18),
			s.Opacity(0),
			s.Overflow(s.Clip),
			s.GroupHover(s.Width(24), s.Opacity(1)),
			s.GroupFocusWithin(s.Width(24), s.Opacity(1)),
			growMotion,
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End), s.Align(s.Center)).Children(func() {
				ui.Button("").Style(
					s.Width(18), s.Height(18), s.Padding(0), s.Radius(999),
					s.Background(s.Transparent), s.BorderWidth(0),
					s.Align(s.Center), s.Justify(s.Center),
					s.Hover(s.Background(s.Palette.SurfacePressed)),
				).Label("关闭会话：" + session.Title).Tooltip("关闭会话").
					OnClick(func() { a.closeSession(session.ID) }).Children(func() {
					ui.Icon(iconX).Style(s.Width(11), s.Height(11))
				})
			})
		})
	})
}

// tabWidths gives one capsule and its title room: normal at rest, the
// remaining deck width for the hovered tab, and a compact ellipsis for the
// others while one is hovered.
func (a *App) tabWidths(id string) (s.Length, s.Length) {
	hovered := a.hoveredSession.Get()
	if hovered == "" {
		return s.Px(360), s.Px(320)
	}
	needsRoom := a.hoveredTabNeedsRoom()
	if hovered != id {
		if needsRoom {
			return s.Px(96), s.Px(60)
		}
		return s.Px(360), s.Px(320)
	}
	if !needsRoom {
		// A title that already fits at rest only makes room for its ×.
		return s.Px(400), s.Px(320)
	}
	available := float32(readerWidth - (len(a.sessions.Get())-1)*96 - 110)
	if available < 260 {
		available = 260
	}
	if available > 560 {
		available = 560
	}
	return s.Px(available), s.Px(available - 64)
}

// hoveredTabNeedsRoom reports whether the hovered title is wider than the
// normal capsule can show, and so needs its neighbours to give way. The
// estimate is the font's width for CJK and Latin text; it only chooses a
// layout, never sizes text.
func (a *App) hoveredTabNeedsRoom() bool {
	hovered := a.hoveredSession.Get()
	if hovered == "" {
		return false
	}
	for _, session := range a.sessions.Get() {
		if session.ID != hovered {
			continue
		}
		var width float32
		for _, r := range session.Title {
			if r >= 0x2E80 {
				width += 12
			} else {
				width += 7
			}
		}
		return width > 320
	}
	return false
}

func (a *App) renameCapsule(session *store.Session) {
	ui.Row().Style(
		s.Gap(4),
		s.Padding(2, 4),
		s.Radius(999),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.BorderStrong),
		s.Background(s.Palette.Surface),
	).Children(func() {
		input := ui.TextInput(a.renameDraft).
			OnSubmit(a.submitRename).
			Label("会话名称")
		input.Style(s.Width(170), s.Height(26), s.Padding(0, 8), s.BorderWidth(0), s.Background(s.Transparent))
		input.Focus()
		a.iconButton("保存名称", iconCheck, a.submitRename)
		a.iconButton("取消重命名", iconX, a.cancelRename)
	})
}

func (a *App) newCapsule() {
	ui.Button("").Style(
		s.Height(28),
		s.Padding(0, 10),
		s.Gap(5),
		s.Radius(999),
		s.BorderWidth(1),
		s.BorderStyle(s.Dashed),
		s.BorderColor(s.Palette.BorderStrong),
		s.Background(s.Transparent),
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		fadeMotion,
	).Label("新建对话").Tooltip("新建对话").OnClick(a.newSession).Children(func() {
		ui.Icon(iconPlus).Style(s.Width(13), s.Height(13))
		ui.Text("新对话").Style(s.NoWrap(true))
	})
}

func (a *App) noticeBar() {
	ui.Show(func() bool { return strings.TrimSpace(a.notice.Get()) != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(2, windowMargin, 0, windowMargin)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.MaxWidth(readerWidth),
				s.Gap(8),
				s.Padding(7, 10),
				s.Radius(8),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Align(s.Center),
				ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionBase}),
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Box().Style(s.Width(2), s.Height(14), s.Radius(1), s.Background(s.Palette.Accent))
				ui.Text(a.notice).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.Text))
				a.iconButton("关闭提示", iconX, func() { a.notice.Set("") })
			})
		})
	})
}

// ------------------------------------------------------------- overlays

func (a *App) palette() {
	ui.Dialog(a.paletteOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(560),
			s.MaxWidth(s.Percent(92)),
			s.MaxHeight(s.Percent(72)),
			s.Padding(0),
			s.Radius(12),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
			overlayMotion,
			overlayEnter,
			overlayExit,
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(0), s.MinHeight(0)).Children(func() {
			search := ui.TextInput(a.paletteQuery).
				Placeholder("搜索会话，或输入命令…").
				OnSubmit(a.paletteFirst)
			search.Label("命令面板")
			search.Style(
				s.Height(48),
				s.Padding(0, 16),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border),
				s.Radius(12, 12, 0, 0),
				s.Background(s.Transparent),
				s.FontSize(14),
			)
			a.paletteFocus = search
			search.Focus()
			ui.ScrollView().Style(s.MaxHeight(420), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Padding(6), s.Gap(1)).Children(func() {
					ui.Show(func() bool { return len(a.paletteSessions()) > 0 }, func() {
						ui.Text("会话").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Padding(6, 10))
						ui.For(a.paletteSessions, func(session *store.Session) string {
							return session.ID
						}, func(session *store.Session) {
							active := func() bool { return a.current.Get() == session.ID }
							a.paletteRow(func() string { return session.Title }, active, func() {
								a.paletteOpen.Set(false)
								a.selectSession(session.ID)
							})
						})
					})
					ui.Text("操作").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Padding(6, 10))
					a.paletteRow(func() string { return "新建对话" }, func() bool { return false }, func() {
						a.paletteOpen.Set(false)
						a.newSession()
					})
					a.paletteRow(func() string { return "打开设置" }, func() bool { return false }, func() {
						a.paletteOpen.Set(false)
						a.showSettings()
					})
					a.paletteRow(func() string {
						if a.dark.Peek() {
							return "切换到浅色"
						}
						return "切换到深色"
					}, func() bool { return false }, func() {
						a.paletteOpen.Set(false)
						a.toggleTheme()
					})
				})
			})
		})
	})
}

func (a *App) paletteRow(label func() string, active func() bool, onPick func()) {
	ui.Row().Style(
		s.Gap(8),
		s.Padding(8, 10),
		s.Radius(7),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.When(active, s.Background(s.Palette.SurfaceHover)),
		fadeMotion,
	).Label(label).OnClick(onPick).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.Grow(1), s.SingleLine(true))
		ui.Show(active, func() {
			ui.Text("当前").Style(s.FontSize(10), s.TextColor(s.Palette.Accent))
		})
	})
}

func (a *App) paletteSessions() []*store.Session {
	query := strings.ToLower(strings.TrimSpace(a.paletteQuery.Get()))
	all := a.sessions.Get()
	out := make([]*store.Session, 0, len(all))
	for _, session := range all {
		if query == "" || strings.Contains(strings.ToLower(session.Title), query) {
			out = append(out, session)
		}
	}
	return out
}

func (a *App) paletteFirst() {
	if sessions := a.paletteSessions(); len(sessions) > 0 {
		a.paletteOpen.Set(false)
		a.selectSession(sessions[0].ID)
		return
	}
	a.paletteOpen.Set(false)
	a.newSession()
}

func (a *App) openPalette() {
	if a.settingsOpen.Peek() {
		return
	}
	a.paletteQuery.Set("")
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	a.paletteOpen.Set(true)
	a.wait(20*time.Millisecond, func() {
		if a.paletteFocus != nil {
			a.paletteFocus.Focus()
		}
	})
}

func (a *App) settingsSheet() {
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(920),
			s.MaxWidth(s.Percent(92)),
			s.Height(660),
			s.MaxHeight(s.Percent(88)),
			s.Padding(0),
			s.Radius(14),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
			s.Overflow(s.Clip),
			overlayMotion,
			overlayEnter,
			overlayExit,
		)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Row().Style(
				s.Height(52),
				s.Padding(0, 18),
				s.Align(s.Center),
				s.Gap(8),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border),
				s.NoShrink(true),
			).Children(func() {
				ui.Text("设置").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.Grow(1))
				a.iconButton("关闭设置", iconX, func() { a.settingsOpen.Set(false) })
			})
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				a.settingsIndex()
				ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(24, 28)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Gap(18)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Text(func() string {
								return sectionTitle(a.section.Get())
							}).Style(s.FontSize(19), s.FontWeight(s.Semibold))
							ui.Text(func() string {
								return sectionDescription(a.section.Get())
							}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
						ui.DynamicOn(a.section.Get, func(section string) {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Gap(18),
								overlayMotion,
								s.Enter(s.Opacity(0), s.Y(4)),
							).Children(func() {
								switch section {
								case sectionAppearance:
									a.appearanceSettings()
								case sectionNetwork:
									a.networkSettings()
								case sectionChat:
									a.chatSettings()
								default:
									a.modelSettings()
								}
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) settingsIndex() {
	items := []struct {
		id    string
		label string
		icon  *ui.SVG
	}{
		{sectionAppearance, "外观", iconSun},
		{sectionChat, "对话", iconBot},
		{sectionNetwork, "网络", iconGlobe},
		{sectionModels, "模型", iconCPU},
	}
	ui.Column().Style(
		s.Width(184),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Padding(10, 8),
		s.Gap(2),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		for _, item := range items {
			item := item
			active := func() bool { return a.section.Get() == item.id }
			ui.Row().Style(
				s.Gap(8),
				s.Padding(7, 9),
				s.Radius(7),
				s.FontSize(13),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.When(active, s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Accent)),
				fadeMotion,
			).Label("设置项：" + item.label).OnClick(func() { a.section.Set(item.id) }).Children(func() {
				ui.Icon(item.icon).Style(s.Width(15), s.Height(15))
				ui.Text(item.label)
			})
		}
	})
}

// confirmDialogs are declared once in the shell so they can open from any
// surface.
func (a *App) confirmDialogs() {
	ui.AlertDialog(a.confirmSession, "删除会话？", func() string {
		if session := a.st.SessionByID(a.pendingSessionID); session != nil {
			return fmt.Sprintf("「%s」中的消息会一并删除，且无法恢复。", session.Title)
		}
		return "其中的消息会一并删除，且无法恢复。"
	},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			a.deleteSession(a.pendingSessionID)
		}},
	)
	ui.AlertDialog(a.confirmProvider, "删除供应商？", func() string {
		if provider := a.st.ProviderByID(a.pendingProvider); provider != nil {
			return fmt.Sprintf("「%s」的 API Key 与模型列表会一并删除。", provider.Name)
		}
		return "API Key 与模型列表会一并删除。"
	},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: func() {
			a.deleteProvider(a.pendingProvider)
		}},
	)
}

// -------------------------------------------------------------------- state

func (a *App) applyTheme() {
	a.c.SetTheme(themeFor(store.Theme(a.themeName.Peek()), a.dark.Peek()))
}

func (a *App) toggleTheme() {
	dark := !a.dark.Peek()
	a.dark.Set(dark)
	a.st.Dark = dark
	a.st.Theme = store.Theme(a.themeName.Peek())
	a.applyTheme()
	a.persist()
}

func (a *App) setThemeName(name store.Theme) {
	if !name.Valid() {
		name = store.ThemePaper
	}
	a.themeName.Set(string(name))
	a.st.Theme = name
	a.st.Dark = a.dark.Peek()
	a.applyTheme()
	a.persist()
}

func (a *App) showSettings() {
	a.paletteOpen.Set(false)
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	a.settingsOpen.Set(true)
	if a.epSelected.Peek() == "" {
		var provider *store.Provider
		if a.st.SelectedProvider != "" {
			provider = a.st.ProviderByID(a.st.SelectedProvider)
		}
		if provider == nil && len(a.st.Providers) > 0 {
			provider = a.st.Providers[0]
		}
		a.loadProvider(provider)
	}
}

func (a *App) currentSession() *store.Session {
	return a.st.SessionByID(a.current.Peek())
}

func (a *App) providerForCurrent() *store.Provider {
	session := a.currentSession()
	if session == nil {
		return nil
	}
	return a.st.ProviderFor(session.ID)
}

func (a *App) effectiveModel() string {
	session := a.currentSession()
	if session == nil {
		return ""
	}
	return a.st.ModelFor(session.ID)
}

func (a *App) effectiveReasoning() store.ReasoningEffort {
	session := a.currentSession()
	if session == nil {
		return ""
	}
	return session.Reasoning
}

func (a *App) persist() {
	var err error
	if a.savePath != "" {
		err = a.st.SaveTo(a.savePath)
	} else {
		err = a.st.Save()
	}
	if err != nil {
		a.notice.Set("保存配置失败：" + err.Error())
	}
}

func (a *App) refreshSessions() {
	a.sessions.Set(append([]*store.Session(nil), a.st.Sessions...))
}

func (a *App) refreshProviders() {
	a.providers.Set(append([]*store.Provider(nil), a.st.Providers...))
}

func (a *App) refreshMessages() {
	session := a.currentSession()
	if session == nil {
		a.messages.Set([]*store.Message{})
		return
	}
	a.messages.Set(append([]*store.Message(nil), session.Messages...))
}

func (a *App) ensureView(message *store.Message) *messageView {
	if view, ok := a.views[message.ID]; ok {
		return view
	}
	view := &messageView{
		text:      ui.NewSignal(message.Content),
		thinking:  ui.NewSignal(message.Thinking),
		done:      ui.NewSignal(true),
		errMsg:    ui.NewSignal(message.Error),
		stopped:   ui.NewSignal(message.Stopped),
		thinkOpen: ui.NewSignal(false),
	}
	a.views[message.ID] = view
	return view
}

func (a *App) newReplyView(message *store.Message) *messageView {
	view := &messageView{
		text:      ui.NewSignal(""),
		thinking:  ui.NewSignal(""),
		done:      ui.NewSignal(false),
		errMsg:    ui.NewSignal(""),
		stopped:   ui.NewSignal(false),
		thinkOpen: ui.NewSignal(true),
	}
	a.views[message.ID] = view
	return view
}

func (a *App) newSession() {
	a.cancelStream()
	session := store.NewSession()
	a.st.Sessions = append([]*store.Session{session}, a.st.Sessions...)
	a.current.Set(session.ID)
	a.messages.Set([]*store.Message{})
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	a.renaming.Set("")
	a.refreshSessions()
	a.persist()
	a.focusComposer()
}

func (a *App) selectSession(id string) {
	if a.current.Peek() == id {
		return
	}
	a.cancelStream()
	a.current.Set(id)
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	a.renaming.Set("")
	a.editing.Set("")
	session := a.st.SessionByID(id)
	if session != nil {
		for _, message := range session.Messages {
			a.ensureView(message)
		}
		a.messages.Set(append([]*store.Message(nil), session.Messages...))
	} else {
		a.messages.Set([]*store.Message{})
	}
	a.jumpTranscriptToEnd()
	a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
	a.focusComposer()
}

func (a *App) requestDeleteSession(id string) {
	a.pendingSessionID = id
	a.confirmSession.Set(true)
}

func (a *App) deleteSession(id string) {
	if a.stream != nil && a.stream.session != nil && a.stream.session.ID == id {
		a.cancelStream()
	}
	remaining := make([]*store.Session, 0, len(a.st.Sessions))
	for _, session := range a.st.Sessions {
		if session.ID != id {
			remaining = append(remaining, session)
		}
	}
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	a.st.Sessions = remaining
	if a.current.Peek() == id {
		a.st.EnsureSession()
		a.current.Set(a.st.Sessions[0].ID)
		a.messages.Set(append([]*store.Message(nil), a.st.Sessions[0].Messages...))
	}
	if a.renaming.Peek() == id {
		a.renaming.Set("")
	}
	a.refreshSessions()
	a.persist()
}

// closeSession closes a tab without asking: the toast offers the undo, which
// is the lighter counterpart of the context menu's permanent delete.
func (a *App) closeSession(id string) {
	session := a.st.SessionByID(id)
	if session == nil {
		return
	}
	index := 0
	for i, candidate := range a.st.Sessions {
		if candidate.ID == id {
			index = i
			break
		}
	}
	wasCurrent := a.current.Peek() == id
	if a.stream != nil && a.stream.session != nil && a.stream.session.ID == id {
		a.cancelStream()
	}
	if a.renaming.Peek() == id {
		a.renaming.Set("")
	}
	a.pickerOpen.Set(false)
	a.effortOpen.Set(false)
	remaining := make([]*store.Session, 0, len(a.st.Sessions)-1)
	remaining = append(remaining, a.st.Sessions[:index]...)
	remaining = append(remaining, a.st.Sessions[index+1:]...)
	a.st.Sessions = remaining
	fallbackID := ""
	if wasCurrent {
		if len(a.st.Sessions) == 0 {
			fallbackID = a.st.EnsureSession().ID
		}
		next := a.st.Sessions[min(index, len(a.st.Sessions)-1)]
		a.current.Set(next.ID)
		a.messages.Set(append([]*store.Message(nil), next.Messages...))
		for _, message := range next.Messages {
			a.ensureView(message)
		}
		a.jumpTranscriptToEnd()
		a.c.After(10*time.Millisecond, a.jumpTranscriptToEnd)
		a.focusComposer()
	}
	a.refreshSessions()
	a.persist()
	if a.c != nil {
		a.c.ToastAction(fmt.Sprintf("已关闭「%s」", session.Title), "撤销", func() {
			a.restoreSession(session, index, wasCurrent, fallbackID)
		})
	}
}

func (a *App) restoreSession(session *store.Session, index int, selectIt bool, fallbackID string) {
	if session == nil || a.st.SessionByID(session.ID) != nil {
		return
	}
	// If closing the last tab created an empty placeholder, undo replaces it
	// rather than leaving two tabs behind.
	if fallbackID != "" && fallbackID != session.ID {
		if fallback := a.st.SessionByID(fallbackID); fallback != nil && len(fallback.Messages) == 0 && fallback.Title == store.DefaultTitle {
			remaining := make([]*store.Session, 0, len(a.st.Sessions)-1)
			for _, candidate := range a.st.Sessions {
				if candidate.ID != fallbackID {
					remaining = append(remaining, candidate)
				}
			}
			a.st.Sessions = remaining
		}
	}
	if index < 0 || index > len(a.st.Sessions) {
		index = len(a.st.Sessions)
	}
	a.st.Sessions = append(a.st.Sessions, nil)
	copy(a.st.Sessions[index+1:], a.st.Sessions[index:])
	a.st.Sessions[index] = session
	if selectIt {
		a.current.Set(session.ID)
		a.messages.Set(append([]*store.Message(nil), session.Messages...))
		for _, message := range session.Messages {
			a.ensureView(message)
		}
		a.focusComposer()
	}
	a.refreshSessions()
	a.persist()
}

func (a *App) beginRename(session *store.Session) {
	a.renameDraft.Set(session.Title)
	a.renaming.Set(session.ID)
	a.confirmSession.Set(false)
}

func (a *App) submitRename() {
	id := a.renaming.Peek()
	if id == "" {
		return
	}
	title := strings.TrimSpace(a.renameDraft.Peek())
	if title == "" {
		a.notice.Set("会话名称不能为空。")
		return
	}
	if session := a.st.SessionByID(id); session != nil {
		session.Title = title
	}
	a.renaming.Set("")
	a.refreshSessions()
	a.persist()
}

func (a *App) cancelRename() {
	a.renaming.Set("")
}

func (a *App) focusComposer() {
	if a.composerEl != nil {
		a.composerEl.Focus()
	}
}

// temperatureText formats a stored temperature for its settings field.
func temperatureText(value *float64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%g", *value)
}

// small helpers -------------------------------------------------------------

var (
	iconButtonStyle = s.Of(
		s.Width(30),
		s.Height(30),
		s.Padding(0),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfaceHover)),
		fadeMotion,
	)
)

// iconButton is a quiet square with a tooltip and an accessibility label.
func (a *App) iconButton(label string, icon *ui.SVG, onClick func()) {
	ui.Button("").Style(iconButtonStyle).Label(label).Tooltip(label).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
	})
}

// textAction is the quiet word action under a message, visible on hover.
func textAction(label string, danger bool, onClick func()) {
	style := s.Of(
		s.Height(24),
		s.Padding(0, 7),
		s.Radius(6),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		fadeMotion,
	)
	if danger {
		style = s.Of(style, s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Danger)))
	}
	ui.Button(label).Style(style).Label(label).OnClick(onClick)
}

// ghostButton is a compact word button used by settings and dialogs.
func ghostButton(label string, onClick func()) {
	ui.Button(label).Style(
		s.Height(30),
		s.Padding(0, 12),
		s.Radius(7),
		s.FontSize(12),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		fadeMotion,
	).OnClick(onClick)
}

// sectionDescription is the sentence under a settings section's title.
func sectionDescription(section string) string {
	switch section {
	case sectionAppearance:
		return "六套纸面与墨色，选一套主题和明暗外观；选择会记住。"
	case sectionNetwork:
		return "选择请求接口时使用的网络通道。"
	case sectionChat:
		return "全局系统提示词与采样温度，附加到每次对话请求。"
	default:
		return "添加任意 OpenAI 兼容的接口，再拉取它的模型列表。"
	}
}

// sectionTitle names the settings section.
func sectionTitle(section string) string {
	switch section {
	case sectionAppearance:
		return "外观"
	case sectionNetwork:
		return "网络"
	case sectionChat:
		return "对话"
	default:
		return "模型"
	}
}

// wait runs a function once the next layout has made an element.
func (a *App) wait(d time.Duration, fn func()) {
	a.c.After(d, fn)
}
