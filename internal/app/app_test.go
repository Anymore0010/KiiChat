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

	if err := tt.Click("关闭会话：第一个"); err == nil {
		t.Fatal("close × was clickable before the tab grew")
	}
	if err := tt.Hover("会话：第一个"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("关闭会话：第一个"); err != nil {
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

	if err := tt.Hover("会话：唯一会话"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("关闭会话：唯一会话"); err != nil {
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

func TestHoveredTabExpandsAndCompressesOthers(t *testing.T) {
	first := store.NewSession()
	first.Title = "第一个" + strings.Repeat("很长", 12)
	second := store.NewSession()
	second.Title = "第二个" + strings.Repeat("很长", 12)
	st := store.Default()
	st.Providers = nil
	st.SelectedProvider = ""
	st.Sessions = []*store.Session{first, second}
	a, tt := testApp(t, st)

	beforeFirst, okFirst := tt.Find("会话：" + first.Title)
	beforeSecond, okSecond := tt.Find("会话：" + second.Title)
	if !okFirst || !okSecond {
		t.Fatalf("tabs missing: %+v %+v", beforeFirst, beforeSecond)
	}
	if err := tt.Hover("会话：" + first.Title); err != nil {
		t.Fatal(err)
	}
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	afterFirst, okFirst := tt.Find("会话：" + first.Title)
	afterSecond, okSecond := tt.Find("会话：" + second.Title)
	if !okFirst || !okSecond {
		t.Fatalf("tabs missing after hover: %+v %+v", afterFirst, afterSecond)
	}
	if afterFirst.W <= beforeFirst.W {
		t.Fatalf("hovered tab did not expand: %v -> %v", beforeFirst.W, afterFirst.W)
	}
	if afterSecond.W >= beforeSecond.W {
		t.Fatalf("other tab did not compress: %v -> %v", beforeSecond.W, afterSecond.W)
	}
	_ = a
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
