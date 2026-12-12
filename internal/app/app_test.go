package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/luzov/kiichat/internal/store"
)

func testApp(t *testing.T, st store.Store) (*App, *ui.Tester) {
	t.Helper()
	a := newApp(st)
	a.savePath = filepath.Join(t.TempDir(), "config.json")
	return a, ui.NewTester(a.View, 1080, 720)
}

func TestWelcomeAndSettings(t *testing.T) {
	st := store.Default()
	st.Sessions = []*store.Session{store.NewSession()}
	a, tt := testApp(t, st)
	_ = a

	if !tt.HasText("从一句话开始") {
		t.Fatalf("no welcome: %q", tt.Texts())
	}
	if !tt.HasText("新建对话") || !tt.HasText("设置") {
		t.Fatalf("no chrome: %q", tt.Texts())
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("添加供应商") || !tt.HasText("接口格式") {
		t.Fatalf("settings did not open: %q", tt.Texts())
	}
	for _, section := range []string{"外观", "网络", "对话", "模型"} {
		if !tt.HasText(section) {
			t.Errorf("section %q missing: %q", section, tt.Texts())
		}
	}
}

func TestRejectedSendKeepsDraftAndShowsNotice(t *testing.T) {
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{store.NewSession()}
	a, tt := testApp(t, st)

	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好")
	if got := a.draft.Peek(); got != "你好" {
		t.Fatalf("draft = %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.draft.Peek(); got != "你好" {
		t.Fatalf("draft lost after rejected send: %q", got)
	}
	if !tt.HasText("还没有可用的供应商，请先打开设置添加一个。") {
		t.Fatalf("notice missing: %q", tt.Texts())
	}
	if len(a.currentSession().Messages) != 0 {
		t.Fatalf("messages = %+v", a.currentSession().Messages)
	}
}

func TestModelPickerBindsProviderAndModel(t *testing.T) {
	provider := store.NewProvider("Mock", "http://127.0.0.1:1/v1")
	provider.Models = []store.ModelInfo{{ID: "mock-1"}, {ID: "mock-2"}}
	st := store.Default()
	st.Providers = []*store.Provider{provider}
	st.SelectedProvider = provider.ID
	session := store.NewSession()
	st.Sessions = []*store.Session{session}
	a, tt := testApp(t, st)
	_ = a

	if err := tt.Click("选择模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("mock-1") || !tt.HasText("mock-2") {
		t.Fatalf("models missing: %q", tt.Texts())
	}
	if err := tt.Click("模型：mock-2（Mock）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if session.Model != "mock-2" || session.ProviderID != provider.ID {
		t.Fatalf("session binding = %+v", session)
	}

	if err := tt.Click("选择思考强度"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("思考强度：高"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if session.Reasoning != store.ReasoningHigh {
		t.Fatalf("reasoning = %q", session.Reasoning)
	}
}

func TestCloseSessionOffersUndo(t *testing.T) {
	first := store.NewSession()
	first.Title = "第一个"
	second := store.NewSession()
	second.Title = "第二个"
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{first, second}
	a, tt := testApp(t, st)

	if err := tt.Hover("侧边栏会话：第一个"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("关闭侧边栏会话：第一个"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.st.Sessions) != 1 || a.current.Peek() != second.ID {
		t.Fatalf("close = %d sessions, current %q", len(a.st.Sessions), a.current.Peek())
	}
	if !tt.HasText("撤销") {
		t.Fatalf("no undo toast: %q", tt.Texts())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.st.Sessions) != 2 || a.current.Peek() != first.ID {
		t.Fatalf("undo = %d sessions, current %q", len(a.st.Sessions), a.current.Peek())
	}
}

func TestCloseLastSessionUndoReplacesPlaceholder(t *testing.T) {
	only := store.NewSession()
	only.Title = "唯一会话"
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{only}
	a, tt := testApp(t, st)

	if err := tt.Hover("侧边栏会话：唯一会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("关闭侧边栏会话：唯一会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.st.Sessions) != 1 || a.st.Sessions[0].ID == only.ID {
		t.Fatalf("placeholder = %+v", a.st.Sessions)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.st.Sessions) != 1 || a.st.Sessions[0].ID != only.ID || a.current.Peek() != only.ID {
		t.Fatalf("undo = %+v current %q", a.st.Sessions, a.current.Peek())
	}
}

func TestWaitingReplyBubble(t *testing.T) {
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	session := store.NewSession()
	user := store.NewMessage(store.RoleUser, "在吗")
	reply := store.NewMessage(store.RoleAssistant, "")
	session.Messages = []*store.Message{user, reply}
	st.Sessions = []*store.Session{session}

	a := newApp(st)
	a.savePath = filepath.Join(t.TempDir(), "config.json")
	a.views[reply.ID] = a.newReplyView(reply)
	tt := ui.NewTester(a.View, 1080, 720)
	if !tt.HasText("正在等待回复…") {
		t.Fatalf("no waiting bubble: %q", tt.Texts())
	}
	a.views[reply.ID].text.Set("到了")
	tt.Frame()
	if tt.HasText("正在等待回复…") {
		t.Fatalf("waiting bubble stayed after the first token: %q", tt.Texts())
	}
}

func TestSidebarQuickSwitch(t *testing.T) {
	first := store.NewSession()
	first.Title = "第一个"
	second := store.NewSession()
	second.Title = "第二个"
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{first, second}
	a, tt := testApp(t, st)

	if err := tt.Click("侧边栏会话：第一个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("侧边栏会话：第二个"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.current.Peek() != second.ID {
		t.Fatalf("quick switch current = %q, want %q", a.current.Peek(), second.ID)
	}
}

func TestMessageScrollRail(t *testing.T) {
	session := store.NewSession()
	for i := 0; i < 24; i++ {
		role := store.RoleUser
		content := "问题"
		if i%2 == 1 {
			role = store.RoleAssistant
			content = "回答\n\n第二段内容，让消息列表足够长，滚动条才会出现并可以跳转。"
		}
		session.Messages = append(session.Messages, store.NewMessage(role, content))
	}
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{session}
	a, tt := testApp(t, st)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("滚动到 55%") {
		t.Fatalf("scroll rail missing: %q", tt.Texts())
	}
	if err := tt.Click("滚动到 55%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.scrollable.Peek() {
		t.Fatal("scroll rail disappeared after jumping")
	}
}

func TestSidebarGroupsAndCollapse(t *testing.T) {
	now := time.Now().Unix()
	makeSession := func(title string, at int64) *store.Session {
		session := store.NewSession()
		session.Title = title
		session.UpdatedAt = at
		return session
	}
	today := makeSession("今天的会话", now)
	yesterday := makeSession("昨天的会话", now-24*60*60)
	older := makeSession("以前的会话", 0)
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{today, yesterday, older}
	a, tt := testApp(t, st)

	for _, label := range []string{"侧边栏会话：今天的会话", "侧边栏会话：昨天的会话", "侧边栏会话：以前的会话", "侧边栏分组：今天", "侧边栏分组：更早"} {
		if !tt.HasText(label) {
			t.Fatalf("sidebar missing %q", label)
		}
	}
	if err := tt.Click("侧边栏分组：今天"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if tt.HasText("侧边栏会话：今天的会话") {
		t.Fatal("collapsed group still shows its session")
	}
	if err := tt.Click("侧边栏分组：今天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("侧边栏会话：今天的会话") {
		t.Fatal("expanded group lost its session")
	}
	if err := tt.Click("折叠侧边栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.HasText("侧边栏会话：今天的会话") {
		t.Fatal("collapsed sidebar still shows sessions")
	}
	if !tt.HasText("展开侧边栏") {
		t.Fatal("no expand control after collapsing")
	}
	_ = a
}

func TestSessionGroupOf(t *testing.T) {
	now := time.Date(2026, 5, 20, 15, 0, 0, 0, time.Local)
	cases := []struct {
		at   int64
		want string
	}{
		{now.Unix(), groupToday},
		{now.AddDate(0, 0, -1).Unix(), groupYesterday},
		{now.AddDate(0, 0, -3).Unix(), groupWeek},
		{now.AddDate(0, 0, -10).Unix(), groupMonth},
		{now.AddDate(0, 0, -40).Unix(), groupOlder},
		{0, groupOlder},
	}
	for _, c := range cases {
		if got := sessionGroupOf(c.at, now); got != c.want {
			t.Errorf("sessionGroupOf(%d) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestModelMetaShowsCatalogParameters(t *testing.T) {
	model := store.ModelInfo{
		ID:                    "group/model",
		DisplayName:           "Model",
		MaxTokens:             328000,
		ContextWindow:         1048000,
		ReasoningLevels:       []string{"low", "high"},
		InputModalities:       []string{"text", "image"},
		OutputModalities:      []string{"text"},
		SupportsTools:         true,
		PriceInputPerMillion:  0.15,
		PriceOutputPerMillion: 0.6,
	}
	meta := modelMeta(model)
	for _, want := range []string{"上下文 1.0M", "输出 328K", "思考 low/high", "模态 文/图 → 文", "工具"} {
		if !strings.Contains(meta, want) {
			t.Errorf("meta %q missing %q", meta, want)
		}
	}
	if price := modelPriceLine(model); price != "输入 $0.15/M · 输出 $0.6/M" {
		t.Errorf("price = %q", price)
	}
}

func TestAppearanceSegmentedControl(t *testing.T) {
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{store.NewSession()}
	a, tt := testApp(t, st)

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("设置项：外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("跟随系统") || !tt.HasText("浅色") || !tt.HasText("深色") {
		t.Fatalf("appearance switcher missing: %q", tt.Texts())
	}
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.st.FollowSystem || a.appearance.Peek() != 0 {
		t.Fatalf("follow system = %v index=%d", a.st.FollowSystem, a.appearance.Peek())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.st.FollowSystem || !a.st.Dark || a.appearance.Peek() != 2 {
		t.Fatalf("dark = %v follow=%v index=%d", a.st.Dark, a.st.FollowSystem, a.appearance.Peek())
	}
}

func TestThemeTogglePersistsChoice(t *testing.T) {
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{store.NewSession()}
	a, tt := testApp(t, st)

	if err := tt.Click("切换到深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.dark.Peek() || !a.st.Dark || a.st.Theme != store.ThemePaper {
		t.Fatalf("theme = %v dark=%v/%q", a.dark.Peek(), a.st.Dark, a.st.Theme)
	}
	if !tt.HasText("切换到浅色") {
		t.Fatalf("theme button did not flip: %q", tt.Texts())
	}
}
