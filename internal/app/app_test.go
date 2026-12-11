package app

import (
	"path/filepath"
	"testing"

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

	if err := tt.Click("选择模型与推理等级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("模型与推理等级") {
		t.Fatalf("picker did not open: %q", tt.Texts())
	}
	if err := tt.Click("模型"); err != nil {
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
