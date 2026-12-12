// Package store holds KiiChat's durable state and its JSON persistence.
//
// The whole app is one small JSON file: providers, conversations, and the
// handful of preferences shown in settings. Messages are kept as plain text;
// the live streaming state lives in the UI layer.
package store

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Role is a message's author, as the APIs name it.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
)

// Wire is the role name sent to an endpoint.
func (r Role) Wire() string { return string(r) }

// Message is one completed turn stored on disk.
type Message struct {
	ID       string `json:"id"`
	Role     Role   `json:"role"`
	Content  string `json:"content"`
	Thinking string `json:"thinking,omitempty"`
	Error    string `json:"error,omitempty"`
	Stopped  bool   `json:"stopped,omitempty"`
}

// NewMessage makes a message with a fresh id.
func NewMessage(role Role, content string) *Message {
	return &Message{ID: NewID(), Role: role, Content: content}
}

// DefaultTitle is the title a conversation starts with.
const DefaultTitle = "新对话"

// ApiFormat is the request/response shape a provider speaks.
type ApiFormat string

const (
	APIOpenAIChat       ApiFormat = "openai-completions"
	APIOpenAIResponses  ApiFormat = "openai-responses"
	APIAnthropicMessage ApiFormat = "anthropic-messages"
)

var APIFormats = []ApiFormat{APIOpenAIChat, APIOpenAIResponses, APIAnthropicMessage}

// Label names the format in the provider editor.
func (a ApiFormat) Label() string {
	switch a {
	case APIOpenAIResponses:
		return "OpenAI Responses"
	case APIAnthropicMessage:
		return "Anthropic Messages"
	default:
		return "OpenAI Chat Completions"
	}
}

// Description explains the format's endpoint and auth.
func (a ApiFormat) Description() string {
	switch a {
	case APIOpenAIResponses:
		return "POST /responses，OpenAI 新接口"
	case APIAnthropicMessage:
		return "POST /messages，Claude 接口（x-api-key）"
	default:
		return "POST /chat/completions，绝大多数兼容接口都用这个"
	}
}

// CompletionEndpoint is the path a chat request goes to.
func (a ApiFormat) CompletionEndpoint() string {
	switch a {
	case APIOpenAIResponses:
		return "responses"
	case APIAnthropicMessage:
		return "messages"
	default:
		return "chat/completions"
	}
}

// Valid reports whether a string names a known format.
func (a ApiFormat) Valid() bool {
	switch a {
	case APIOpenAIChat, APIOpenAIResponses, APIAnthropicMessage:
		return true
	}
	return false
}

// ReasoningEffort asks a model for more or less thinking.
type ReasoningEffort string

const (
	ReasoningLow    ReasoningEffort = "low"
	ReasoningMedium ReasoningEffort = "medium"
	ReasoningHigh   ReasoningEffort = "high"
)

var ReasoningEfforts = []ReasoningEffort{ReasoningLow, ReasoningMedium, ReasoningHigh}

// Valid reports whether the effort is one the app knows.
func (r ReasoningEffort) Valid() bool {
	switch r {
	case ReasoningLow, ReasoningMedium, ReasoningHigh:
		return true
	}
	return false
}

// Label is the Chinese name shown on the picker's effort sheet.
func (r ReasoningEffort) Label() string {
	switch r {
	case ReasoningLow:
		return "低"
	case ReasoningMedium:
		return "中"
	case ReasoningHigh:
		return "高"
	}
	return "默认"
}

// Description is the one-line explanation under a choice.
func (r ReasoningEffort) Description() string {
	switch r {
	case ReasoningLow:
		return "更快，推理更少"
	case ReasoningMedium:
		return "速度与深度平衡"
	case ReasoningHigh:
		return "更深入，可能更慢"
	}
	return "不指定，由接口与模型决定"
}

// ThinkingBudget is the Anthropic extended-thinking budget for the effort.
func (r ReasoningEffort) ThinkingBudget() uint32 {
	switch r {
	case ReasoningLow:
		return 1024
	case ReasoningMedium:
		return 4096
	case ReasoningHigh:
		return 8192
	}
	return 0
}

// ModelInfo is one model a provider offers, with the catalog parameters the
// app can show: display name, limits, reasoning levels, modalities, tool
// support and price.
type ModelInfo struct {
	ID                    string   `json:"id"`
	DisplayName           string   `json:"display_name,omitempty"`
	MaxTokens             uint32   `json:"max_tokens,omitempty"`
	ContextWindow         uint32   `json:"context_window,omitempty"`
	ReasoningLevels       []string `json:"reasoning_levels,omitempty"`
	InputModalities       []string `json:"input_modalities,omitempty"`
	OutputModalities      []string `json:"output_modalities,omitempty"`
	SupportsTools         bool     `json:"supports_tools,omitempty"`
	PriceInputPerMillion  float64  `json:"price_input_per_million,omitempty"`
	PriceOutputPerMillion float64  `json:"price_output_per_million,omitempty"`
}

// UnmarshalJSON accepts both the old bare id and the richer object, including
// the aliases vendors use for the limits.
func (m *ModelInfo) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var id string
		if err := json.Unmarshal(data, &id); err != nil {
			return err
		}
		m.ID = id
		return nil
	}
	var raw struct {
		ID                    string   `json:"id"`
		DisplayName           string   `json:"display_name"`
		MaxTokens             uint32   `json:"max_tokens"`
		MaxCompletionTokens   uint32   `json:"max_completion_tokens"`
		MaxOutputTokens       uint32   `json:"max_output_tokens"`
		ContextWindow         uint32   `json:"context_window"`
		ContextLength         uint32   `json:"context_length"`
		ReasoningLevels       []string `json:"reasoning_levels"`
		InputModalities       []string `json:"input_modalities"`
		OutputModalities      []string `json:"output_modalities"`
		SupportsTools         bool     `json:"supports_tools"`
		PriceInputPerMillion  float64  `json:"price_input_per_million"`
		PriceOutputPerMillion float64  `json:"price_output_per_million"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	m.ID = raw.ID
	m.DisplayName = raw.DisplayName
	m.MaxTokens = firstNonZero(raw.MaxTokens, raw.MaxCompletionTokens, raw.MaxOutputTokens)
	m.ContextWindow = firstNonZero(raw.ContextWindow, raw.ContextLength)
	m.ReasoningLevels = raw.ReasoningLevels
	m.InputModalities = raw.InputModalities
	m.OutputModalities = raw.OutputModalities
	m.SupportsTools = raw.SupportsTools
	m.PriceInputPerMillion = raw.PriceInputPerMillion
	m.PriceOutputPerMillion = raw.PriceOutputPerMillion
	return nil
}

func firstNonZero(values ...uint32) uint32 {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

// Provider is one OpenAI-compatible endpoint.
type Provider struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	BaseURL string      `json:"base_url"`
	APIKey  string      `json:"api_key"`
	Models  []ModelInfo `json:"models"`
	API     ApiFormat   `json:"api"`
}

// NewProvider makes an empty provider with the Chat Completions default.
func NewProvider(name, baseURL string) *Provider {
	return &Provider{
		ID:      NewID(),
		Name:    name,
		BaseURL: baseURL,
		API:     APIOpenAIChat,
	}
}

// APIKeyPlain returns the key as it should be sent on the wire.
func (p *Provider) APIKeyPlain() string { return DecodeAPIKey(p.APIKey) }

// SetAPIKey stores a key in the at-rest encoded form.
func (p *Provider) SetAPIKey(plain string) { p.APIKey = EncodeAPIKey(plain) }

// HasModel reports whether the provider offers the id.
func (p *Provider) HasModel(id string) bool {
	for _, m := range p.Models {
		if m.ID == id {
			return true
		}
	}
	return false
}

// ModelByID returns the catalog entry for a model, or nil.
func (p *Provider) ModelByID(id string) *ModelInfo {
	for i := range p.Models {
		if p.Models[i].ID == id {
			return &p.Models[i]
		}
	}
	return nil
}

// Session is one conversation.
type Session struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// UpdatedAt is Unix seconds of the last message sent, for the sidebar's
	// date groups. Zero is a session from a config that predates it.
	UpdatedAt  int64           `json:"updated_at,omitempty"`
	ProviderID string          `json:"provider_id,omitempty"`
	Model      string          `json:"model,omitempty"`
	Reasoning  ReasoningEffort `json:"reasoning,omitempty"`
	Messages   []*Message      `json:"messages"`
}

// NewSession makes the empty conversation a new chat starts with.
func NewSession() *Session {
	now := time.Now().Unix()
	return &Session{ID: NewID(), Title: DefaultTitle, UpdatedAt: now, Messages: []*Message{}}
}

// ChatMessage is one turn as the API layer sees it.
type ChatMessage struct {
	Role    Role
	Content string
}

// RequestMessages returns what the next request should carry: completed turns
// only, with no failed or empty assistant placeholder.
func (s *Session) RequestMessages() []ChatMessage {
	out := make([]ChatMessage, 0, len(s.Messages))
	for _, m := range s.Messages {
		if m.Content == "" || m.Error != "" {
			continue
		}
		out = append(out, ChatMessage{Role: m.Role, Content: m.Content})
	}
	return out
}

// TitleFrom derives a conversation title from the first line of a message.
func TitleFrom(text string) string {
	line := strings.TrimSpace(text)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	runes := []rune(line)
	if len(runes) == 0 {
		return DefaultTitle
	}
	if len(runes) > 24 {
		return string(runes[:24]) + "…"
	}
	return string(runes)
}

// Theme is one of the app's built-in color themes. The light or dark
// appearance is Store.Dark, so every theme comes in both.
type Theme string

const (
	ThemePaper   Theme = "paper"
	ThemeMist    Theme = "mist"
	ThemeMeadow  Theme = "meadow"
	ThemeDusk    Theme = "dusk"
	ThemeTide    Theme = "tide"
	ThemeApricot Theme = "apricot"
)

// Themes are the built-in themes, in the order settings shows them.
var Themes = []Theme{ThemePaper, ThemeMist, ThemeMeadow, ThemeDusk, ThemeTide, ThemeApricot}

// Valid reports whether the theme is one the app has.
func (t Theme) Valid() bool {
	for _, known := range Themes {
		if t == known {
			return true
		}
	}
	return false
}

// Label is the theme's Chinese name.
func (t Theme) Label() string {
	switch t {
	case ThemeMist:
		return "晨雾"
	case ThemeMeadow:
		return "草甸"
	case ThemeDusk:
		return "暮色"
	case ThemeTide:
		return "潮汐"
	case ThemeApricot:
		return "杏色"
	default:
		return "纸面"
	}
}

// Magpie is the default provider: a local gateway that fans one
// OpenAI-compatible address out to the models behind it.
const (
	MagpieProviderID = "magpie"
	MagpieName       = "Magpie"
	MagpieBaseURL    = "http://127.0.0.1:3425/v1"
	MagpieAPIKey     = "magpie"
	MagpieModel      = "group/deepseek-flash"
)

// NewMagpie returns the provider a fresh install starts with.
func NewMagpie() *Provider {
	return &Provider{
		ID:      MagpieProviderID,
		Name:    MagpieName,
		BaseURL: MagpieBaseURL,
		APIKey:  MagpieAPIKey,
		Models: []ModelInfo{{
			ID:               MagpieModel,
			DisplayName:      "DeepSeek Flash",
			MaxTokens:        328000,
			ContextWindow:    1048000,
			ReasoningLevels:  []string{"low", "high", "max"},
			InputModalities:  []string{"text", "image"},
			OutputModalities: []string{"text"},
			SupportsTools:    true,
		}},
		API: APIOpenAIChat,
	}
}

// ProxyMode is how outbound requests reach the network.
type ProxyMode string

const (
	ProxySystem ProxyMode = "system"
	ProxyNone   ProxyMode = "none"
	ProxyCustom ProxyMode = "custom"
)

// Proxy is the network setting.
type Proxy struct {
	Mode ProxyMode `json:"mode"`
	URL  string    `json:"url,omitempty"`
}

// Valid reports whether the mode is known.
func (p Proxy) Valid() bool {
	switch p.Mode {
	case ProxySystem, ProxyNone, ProxyCustom:
		return true
	}
	return false
}

// Store is everything the app persists.
type Store struct {
	Providers        []*Provider `json:"providers"`
	Sessions         []*Session  `json:"sessions"`
	SelectedProvider string      `json:"selected_provider,omitempty"`
	SystemPrompt     string      `json:"system_prompt,omitempty"`
	Temperature      *float64    `json:"temperature,omitempty"`
	Theme            Theme       `json:"theme,omitempty"`
	Dark             bool        `json:"dark,omitempty"`
	// FollowSystem makes the window track the OS light/dark appearance.
	FollowSystem     bool  `json:"follow_system,omitempty"`
	Proxy            Proxy `json:"proxy,omitempty"`
	SidebarCollapsed bool  `json:"sidebar_collapsed,omitempty"`
	// MagpieSeeded records that an existing config was given the default
	// provider once, so deleting it keeps it deleted.
	MagpieSeeded bool `json:"magpie_seeded,omitempty"`
}

// Default returns the store a fresh install starts with: Magpie, the local
// gateway, selected and ready for its default model.
func Default() Store {
	magpie := NewMagpie()
	return Store{
		Providers:        []*Provider{magpie},
		Sessions:         []*Session{},
		SelectedProvider: magpie.ID,
		Theme:            ThemePaper,
		Proxy:            Proxy{Mode: ProxySystem},
		MagpieSeeded:     true,
	}
}

// Provider finds one by id.
func (s *Store) ProviderByID(id string) *Provider {
	for _, p := range s.Providers {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// SessionByID finds one by id.
func (s *Store) SessionByID(id string) *Session {
	for _, c := range s.Sessions {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// ProviderFor is the provider a conversation talks to: its own binding, else
// the selected one, else the first configured provider.
func (s *Store) ProviderFor(sessionID string) *Provider {
	if session := s.SessionByID(sessionID); session != nil {
		if p := s.ProviderByID(session.ProviderID); p != nil {
			return p
		}
	}
	if p := s.ProviderByID(s.SelectedProvider); p != nil {
		return p
	}
	if len(s.Providers) > 0 {
		return s.Providers[0]
	}
	return nil
}

// ModelFor is the model the conversation actually uses: its own when the
// provider offers it, else the provider's first.
func (s *Store) ModelFor(sessionID string) string {
	p := s.ProviderFor(sessionID)
	if p == nil {
		return ""
	}
	if session := s.SessionByID(sessionID); session != nil && p.HasModel(session.Model) {
		return session.Model
	}
	if len(p.Models) > 0 {
		return p.Models[0].ID
	}
	return ""
}

// EnsureSession creates the first conversation when the store is empty.
func (s *Store) EnsureSession() *Session {
	if len(s.Sessions) == 0 {
		s.Sessions = append(s.Sessions, NewSession())
	}
	return s.Sessions[0]
}

// ConfigDir is the directory holding config.json and install.key.
func ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "KiiChat"), nil
}

// ConfigPath is the full path of config.json.
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads the store, moving aside a file it cannot parse.
//
// A warning is returned for the UI when reading or parsing failed; the app
// then starts empty without ever overwriting the damaged file.
func Load() (Store, string) {
	path, err := ConfigPath()
	if err != nil {
		return Default(), "找不到配置目录：" + err.Error()
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), ""
	}
	if err != nil {
		return Default(), fmt.Sprintf("无法读取配置文件（%v），已以空配置启动。", err)
	}
	var st Store
	if err := json.Unmarshal(data, &st); err != nil {
		backup := path + ".invalid"
		warning := fmt.Sprintf("配置文件无法解析（%v），已以空配置启动。", err)
		if renameErr := os.Rename(path, backup); renameErr == nil {
			warning = fmt.Sprintf("配置文件无法解析（%v），已备份为 %s 并以空配置启动。", err, backup)
		}
		return Default(), warning
	}
	st.normalize()
	return st, ""
}

// normalize fills defaults and repairs fields written by older releases.
func (s *Store) normalize() {
	if s.Providers == nil {
		s.Providers = []*Provider{}
	}
	if s.Sessions == nil {
		s.Sessions = []*Session{}
	}
	// Releases before themes-by-name stored "light" or "dark" here.
	switch string(s.Theme) {
	case "", "light":
		s.Theme = ThemePaper
	case "dark":
		s.Theme = ThemePaper
		s.Dark = true
	default:
		if !s.Theme.Valid() {
			s.Theme = ThemePaper
		}
	}
	if !s.MagpieSeeded {
		hasMagpie := false
		for _, p := range s.Providers {
			if p.ID == MagpieProviderID || strings.Contains(p.BaseURL, "127.0.0.1:3425") {
				hasMagpie = true
				break
			}
		}
		if !hasMagpie {
			s.Providers = append([]*Provider{NewMagpie()}, s.Providers...)
		}
		// Magpie is the default provider: new conversations start on it,
		// while conversations already bound to another provider keep it.
		s.SelectedProvider = MagpieProviderID
		s.MagpieSeeded = true
	}
	if !s.Proxy.Valid() {
		s.Proxy = Proxy{Mode: ProxySystem}
	}
	if s.Temperature != nil {
		v := *s.Temperature
		if v < 0 || v > 2 {
			s.Temperature = nil
		}
	}
	if s.SelectedProvider != "" && s.ProviderByID(s.SelectedProvider) == nil {
		s.SelectedProvider = ""
	}
	for _, p := range s.Providers {
		if p.ID == "" {
			p.ID = NewID()
		}
		if !p.API.Valid() {
			p.API = APIOpenAIChat
		}
		if p.Models == nil {
			p.Models = []ModelInfo{}
		}
		// A plaintext key from an old release stays readable; SaveTo encodes
		// it on the copy it writes, without touching the real config here.
	}
	for _, c := range s.Sessions {
		if c.ID == "" {
			c.ID = NewID()
		}
		if strings.TrimSpace(c.Title) == "" {
			c.Title = DefaultTitle
		}
		if !c.Reasoning.Valid() {
			c.Reasoning = ""
		}
		if c.Messages == nil {
			c.Messages = []*Message{}
		}
		for _, m := range c.Messages {
			if m.ID == "" {
				m.ID = NewID()
			}
			if m.Role == "" {
				m.Role = RoleUser
			}
		}
	}
}

// Save writes the whole store atomically: to a sibling file, then replaces.
func (s *Store) Save() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return s.SaveTo(path)
}

// SaveTo writes the store to a path, creating its directory. Tests use it.
func (s *Store) SaveTo(path string) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s：%w", dir, err)
		}
	}
	// Encode plaintext keys on a copy, so a fresh default's "magpie" key is
	// obfuscated on disk without changing the value the app reads.
	snapshot := *s
	snapshot.Providers = make([]*Provider, len(s.Providers))
	for i, provider := range s.Providers {
		copied := *provider
		if copied.APIKey != "" && !strings.HasPrefix(copied.APIKey, apiKeyPrefix) {
			copied.APIKey = EncodeAPIKey(copied.APIKey)
		}
		snapshot.Providers[i] = &copied
	}
	data, err := json.MarshalIndent(&snapshot, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入 %s：%w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换 %s：%w", path, err)
	}
	return nil
}

// NewID returns a random 32-character hex id.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

const apiKeyPrefix = "enc:v1:"

func installKeyPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "install.key"), nil
}

// loadInstallKey reads the per-install obfuscation key, creating it once.
func loadInstallKey() [32]byte {
	var key [32]byte
	path, err := installKeyPath()
	if err == nil {
		if data, readErr := os.ReadFile(path); readErr == nil && len(data) == 32 {
			copy(key[:], data)
			return key
		}
	}
	if _, err := rand.Read(key[:]); err != nil {
		for i := range key {
			key[i] = byte(time.Now().UnixNano() >> (i % 8 * 8))
		}
	}
	if path != "" {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, key[:], 0o600)
	}
	return key
}

func xorBytes(data []byte, key [32]byte) []byte {
	out := make([]byte, len(data))
	for i, b := range data {
		out[i] = b ^ key[i%len(key)]
	}
	return out
}

// EncodeAPIKey hides a key at rest. This is obfuscation against a casually
// shared config, not OS-level encryption.
func EncodeAPIKey(plain string) string {
	if plain == "" {
		return ""
	}
	return EncodeAPIKeyWith(plain, loadInstallKey())
}

// DecodeAPIKey reads an encoded key; a plaintext legacy key passes through.
func DecodeAPIKey(stored string) string {
	if stored == "" {
		return ""
	}
	return DecodeAPIKeyWith(stored, loadInstallKey())
}

// EncodeAPIKeyWith is EncodeAPIKey with an explicit key, for tests.
func EncodeAPIKeyWith(plain string, key [32]byte) string {
	mixed := xorBytes([]byte(plain), key)
	return apiKeyPrefix + base64.StdEncoding.EncodeToString(mixed)
}

// DecodeAPIKeyWith is DecodeAPIKey with an explicit key, for tests.
func DecodeAPIKeyWith(stored string, key [32]byte) string {
	if !strings.HasPrefix(stored, apiKeyPrefix) {
		return stored
	}
	mixed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, apiKeyPrefix))
	if err != nil {
		return ""
	}
	return string(xorBytes(mixed, key))
}
