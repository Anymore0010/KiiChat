package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The API format names are the config file's contract.
func TestApiFormatsRoundTrip(t *testing.T) {
	for _, format := range APIFormats {
		store := Default()
		provider := NewProvider("Mock", "http://127.0.0.1:1/v1")
		provider.API = format
		store.Providers = []*Provider{provider}
		store.Sessions = []*Session{NewSession()}

		data, err := json.Marshal(store)
		if err != nil {
			t.Fatal(err)
		}
		var parsed Store
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		parsed.normalize()
		if parsed.Providers[0].API != format {
			t.Fatalf("format %q became %q", format, parsed.Providers[0].API)
		}
	}
}

// A config written by the Rust release has no api, max_tokens, theme or proxy.
func TestLegacyConfigDefaults(t *testing.T) {
	raw := `{
		"providers": [{
			"id": "p", "name": "Mock", "base_url": "http://127.0.0.1:1/v1",
			"api_key": "", "models": ["mock-mini"]
		}],
		"sessions": [{"id": "s", "title": "旧会话", "provider_id": null, "model": null}]
	}`
	var store Store
	if err := json.Unmarshal([]byte(raw), &store); err != nil {
		t.Fatal(err)
	}
	store.normalize()
	provider := store.ProviderByID("p")
	if provider == nil {
		t.Fatalf("legacy provider missing: %+v", store.Providers)
	}
	if provider.API != APIOpenAIChat {
		t.Fatalf("api = %q", provider.API)
	}
	if store.Theme != ThemePaper || store.Dark || store.Proxy.Mode != ProxySystem {
		t.Fatalf("theme/proxy = %q dark=%v/%q", store.Theme, store.Dark, store.Proxy.Mode)
	}
	if store.ProviderByID(MagpieProviderID) == nil {
		t.Fatal("default Magpie provider was not seeded")
	}
	if store.Sessions[0].ProviderID != "" || store.Sessions[0].Model != "" {
		t.Fatalf("nullable bindings did not decode empty: %+v", store.Sessions[0])
	}
}

func TestModelListAcceptsIDsAndObjects(t *testing.T) {
	raw := `{"providers":[{
		"id":"p","name":"Mock","base_url":"http://x/v1","api_key":"",
		"models":["legacy-id",{
			"id":"rich","display_name":"Rich Model","max_tokens":4096,"context_window":128000,
			"reasoning_levels":["low","high"],"input_modalities":["text","image"],
			"output_modalities":["text"],"supports_tools":true,
			"price_input_per_million":0.15,"price_output_per_million":0.6
		}]
	}],"sessions":[]}`
	var store Store
	if err := json.Unmarshal([]byte(raw), &store); err != nil {
		t.Fatal(err)
	}
	store.normalize()
	provider := store.ProviderByID("p")
	if provider == nil {
		t.Fatalf("provider missing: %+v", store.Providers)
	}
	models := provider.Models
	if len(models) != 2 || models[0].ID != "legacy-id" || models[1].MaxTokens != 4096 {
		t.Fatalf("models = %+v", models)
	}
	rich := provider.ModelByID("rich")
	if rich == nil || rich.DisplayName != "Rich Model" || !rich.SupportsTools {
		t.Fatalf("rich = %+v", rich)
	}
	if len(rich.ReasoningLevels) != 2 || rich.PriceInputPerMillion != 0.15 {
		t.Fatalf("rich params = %+v", rich)
	}
	if provider.ModelByID("missing") != nil {
		t.Fatal("unexpected model")
	}
}

func TestAPIKeyObfuscation(t *testing.T) {
	key := [32]byte{7, 1, 2, 3}
	plain := "sk-test-中文-and-ascii"
	encoded := EncodeAPIKeyWith(plain, key)
	if !strings.HasPrefix(encoded, "enc:v1:") || strings.Contains(encoded, plain) {
		t.Fatalf("encoded = %q", encoded)
	}
	if got := DecodeAPIKeyWith(encoded, key); got != plain {
		t.Fatalf("decoded = %q", got)
	}
	if got := DecodeAPIKeyWith("sk-legacy", key); got != "sk-legacy" {
		t.Fatalf("legacy key = %q", got)
	}
}

func TestNewSessionHasUpdateTime(t *testing.T) {
	if NewSession().UpdatedAt == 0 {
		t.Fatal("new session has no UpdatedAt; it will land in the oldest sidebar group")
	}
}

func TestTitleFrom(t *testing.T) {
	cases := map[string]string{
		"  你好  ":                "你好",
		"第一行\n第二行":              "第一行",
		"":                      DefaultTitle,
		strings.Repeat("长", 30): strings.Repeat("长", 24) + "…",
	}
	for input, want := range cases {
		if got := TitleFrom(input); got != want {
			t.Errorf("TitleFrom(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRequestMessagesSkipsEmptyAndFailed(t *testing.T) {
	session := NewSession()
	session.Messages = []*Message{
		{ID: "1", Role: RoleUser, Content: "你好"},
		{ID: "2", Role: RoleAssistant, Content: ""},
		{ID: "3", Role: RoleAssistant, Content: "失败的回答", Error: "boom"},
		{ID: "4", Role: RoleAssistant, Content: "答"},
	}
	got := session.RequestMessages()
	if len(got) != 2 || got[0].Content != "你好" || got[1].Content != "答" {
		t.Fatalf("messages = %+v", got)
	}
}

func TestProviderForAndModelFallback(t *testing.T) {
	first := NewProvider("First", "http://a/v1")
	first.Models = []ModelInfo{{ID: "a-1"}}
	second := NewProvider("Second", "http://b/v1")
	second.Models = []ModelInfo{{ID: "b-1"}, {ID: "b-2"}}
	store := Default()
	store.Providers = []*Provider{first, second}
	store.SelectedProvider = first.ID
	session := NewSession()
	session.ProviderID = second.ID
	session.Model = "missing"
	store.Sessions = []*Session{session}

	if got := store.ProviderFor(session.ID); got != second {
		t.Fatalf("provider = %+v", got)
	}
	if got := store.ModelFor(session.ID); got != "b-1" {
		t.Fatalf("model = %q", got)
	}
	session.ProviderID = ""
	if got := store.ProviderFor(session.ID); got != first {
		t.Fatalf("selected provider = %+v", got)
	}
}

func TestSaveToWritesCompleteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	store := Default()
	provider := NewProvider("Mock", "http://x/v1")
	provider.Models = []ModelInfo{{ID: "m", MaxTokens: 2048, ContextWindow: 8000}}
	store.Providers = []*Provider{provider}
	store.Sessions = []*Session{NewSession()}
	store.SystemPrompt = "简洁。"
	store.FollowSystem = true
	temperature := 0.3
	store.Temperature = &temperature
	if err := store.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parsed Store
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Providers[0].Models[0].MaxTokens != 2048 || parsed.SystemPrompt != "简洁。" {
		t.Fatalf("round trip = %+v", parsed)
	}
	if !parsed.FollowSystem {
		t.Fatal("follow_system was not saved")
	}
	if parsed.Temperature == nil || *parsed.Temperature != 0.3 {
		t.Fatalf("temperature = %v", parsed.Temperature)
	}
}

func TestMagpieIsTheDefault(t *testing.T) {
	store := Default()
	magpie := store.ProviderByID(MagpieProviderID)
	if magpie == nil || store.SelectedProvider != MagpieProviderID {
		t.Fatalf("default provider = %+v selected %q", magpie, store.SelectedProvider)
	}
	if magpie.BaseURL != MagpieBaseURL || magpie.APIKeyPlain() != MagpieAPIKey {
		t.Fatalf("magpie = %+v key %q", magpie, magpie.APIKeyPlain())
	}
	if store.Theme != ThemePaper || store.Dark {
		t.Fatalf("theme = %q dark=%v", store.Theme, store.Dark)
	}
	session := NewSession()
	store.Sessions = []*Session{session}
	if got := store.ModelFor(session.ID); got != MagpieModel {
		t.Fatalf("default model = %q", got)
	}
}

func TestLegacyDarkThemeMigrates(t *testing.T) {
	raw := `{"providers":[],"sessions":[],"theme":"dark"}`
	var store Store
	if err := json.Unmarshal([]byte(raw), &store); err != nil {
		t.Fatal(err)
	}
	store.normalize()
	if store.Theme != ThemePaper || !store.Dark {
		t.Fatalf("theme = %q dark=%v", store.Theme, store.Dark)
	}
}

func TestReasoningEffortContract(t *testing.T) {
	if ReasoningHigh.ThinkingBudget() != 8192 || !ReasoningLow.Valid() || ReasoningEffort("max").Valid() {
		t.Fatal("effort contract changed")
	}
	if string(ReasoningMedium) != "medium" {
		t.Fatalf("wire name = %q", ReasoningMedium)
	}
}
