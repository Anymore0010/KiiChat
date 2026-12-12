// Package api speaks the three OpenAI-compatible request shapes and parses
// their streaming replies.
//
// Everything here blocks; the UI calls Stream and FetchModels from a
// goroutine and posts the events it gets back to the main thread.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/luzov/kiichat/internal/store"
)

// EventKind is what a streaming event carries.
type EventKind int

const (
	EventDelta EventKind = iota
	EventThinking
	EventDone
	EventError
)

// Event is one thing that happened while a reply streamed in.
type Event struct {
	Kind EventKind
	Text string
}

// ChatRequest is everything one completion needs.
type ChatRequest struct {
	BaseURL  string
	APIKey   string
	API      store.ApiFormat
	Model    string
	Messages []store.ChatMessage
	// OutputCap is the Messages API's required max_tokens: the model's
	// advertised output limit, or a fallback. Chat/Responses send no limit.
	OutputCap    uint32
	SystemPrompt string
	Temperature  *float64
	Reasoning    store.ReasoningEffort
	Proxy        store.Proxy
}

// NormalizeBase trims trailing slashes and appends /v1 to a bare host.
func NormalizeBase(raw string) string {
	trimmed := strings.TrimSpace(strings.TrimRight(raw, "/"))
	afterScheme := trimmed
	if _, rest, ok := strings.Cut(trimmed, "://"); ok {
		afterScheme = rest
	}
	if !strings.Contains(afterScheme, "/") {
		return trimmed + "/v1"
	}
	return trimmed
}

func systemText(configured string, messages []store.ChatMessage) string {
	parts := []string{}
	if p := strings.TrimSpace(configured); p != "" {
		parts = append(parts, p)
	}
	for _, m := range messages {
		if m.Role == store.RoleSystem {
			parts = append(parts, m.Content)
		}
	}
	return strings.Join(parts, "\n\n")
}

func chatMessages(messages []store.ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		if m.Role == store.RoleSystem {
			continue
		}
		out = append(out, map[string]any{"role": m.Role.Wire(), "content": m.Content})
	}
	return out
}

func responsesInput(messages []store.ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		if m.Role == store.RoleSystem {
			continue
		}
		kind := "input_text"
		if m.Role == store.RoleAssistant {
			kind = "output_text"
		}
		out = append(out, map[string]any{
			"role":    m.Role.Wire(),
			"content": []map[string]any{{"type": kind, "text": m.Content}},
		})
	}
	return out
}

func anthropicMessages(messages []store.ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		if m.Role == store.RoleSystem {
			continue
		}
		out = append(out, map[string]any{"role": m.Role.Wire(), "content": m.Content})
	}
	return out
}

// anthropicFallbackCap is the required max_tokens for Messages when the
// catalog does not advertise one.
const anthropicFallbackCap uint32 = 8192

// buildRequest maps one conversation onto a shape. It is pure so tests can
// pin every field that a vendor is picky about.
func buildRequest(req ChatRequest) (string, map[string]any) {
	base := NormalizeBase(req.BaseURL)
	system := systemText(req.SystemPrompt, req.Messages)
	var endpoint string
	body := map[string]any{
		"model":  req.Model,
		"stream": true,
	}
	switch req.API {
	case store.APIOpenAIResponses:
		// The output limit is the model's own; do not pin one here.
		body["input"] = responsesInput(req.Messages)
		if system != "" {
			body["instructions"] = system
		}
		if req.Reasoning.Valid() {
			body["reasoning"] = map[string]any{"effort": string(req.Reasoning)}
		}
		endpoint = "responses"
	case store.APIAnthropicMessage:
		// Messages requires a cap. Use the catalog's output limit when it
		// has one; extended thinking must still fit under it.
		capTokens := req.OutputCap
		if capTokens == 0 {
			capTokens = anthropicFallbackCap
		}
		body["max_tokens"] = capTokens
		body["messages"] = anthropicMessages(req.Messages)
		if system != "" {
			body["system"] = system
		}
		if req.Reasoning.Valid() {
			budget := req.Reasoning.ThinkingBudget()
			body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
			if wanted := budget + 1024; wanted > capTokens {
				body["max_tokens"] = wanted
			}
		}
		endpoint = "messages"
	default:
		conversation := []map[string]any{}
		if system != "" {
			conversation = append(conversation, map[string]any{
				"role":    store.RoleSystem.Wire(),
				"content": system,
			})
		}
		conversation = append(conversation, chatMessages(req.Messages)...)
		body["messages"] = conversation
		if req.Reasoning.Valid() {
			body["reasoning_effort"] = string(req.Reasoning)
		}
		endpoint = "chat/completions"
	}
	if req.Temperature != nil {
		temperature := *req.Temperature
		if req.API == store.APIAnthropicMessage {
			if temperature > 1 {
				temperature = 1
			}
			// Extended thinking wants the provider's own sampling.
			if req.Reasoning.Valid() {
				temperature = -1
			}
		}
		if temperature >= 0 {
			body["temperature"] = temperature
		}
	}
	return fmt.Sprintf("%s/%s", base, endpoint), body
}

func authorize(req *http.Request, api store.ApiFormat, key string) {
	if key == "" {
		return
	}
	if api == store.APIAnthropicMessage {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", anthropicVersion)
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
}

const anthropicVersion = "2023-06-01"

func newClient(proxy store.Proxy, timeout time.Duration) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	switch proxy.Mode {
	case store.ProxyNone:
		transport.Proxy = nil
	case store.ProxyCustom:
		raw := strings.TrimSpace(proxy.URL)
		if raw == "" {
			return nil, errors.New("自定义代理地址为空")
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("代理地址无效（%s）：%w", proxy.URL, err)
		}
		transport.Proxy = http.ProxyURL(u)
	default:
		transport.Proxy = systemProxy
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

func describe(err error) string {
	if err == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(err.Error())
	for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(cause) {
		b.WriteString(" → ")
		b.WriteString(cause.Error())
	}
	return b.String()
}

func truncate(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

const streamIdleTimeout = 120 * time.Second

// FetchModels gets the provider's catalog from {base}/models.
func FetchModels(ctx context.Context, baseURL, apiKey string, api store.ApiFormat, proxy store.Proxy) ([]store.ModelInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, err := newClient(proxy, 30*time.Second)
	if err != nil {
		return nil, err
	}
	endpoint := NormalizeBase(baseURL) + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	authorize(req, api, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败：%s", endpoint, describe(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %s：%s", resp.Status, truncate(string(body), 300))
	}
	models, err := parseModels(body)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("接口没有返回模型：%s", truncate(string(body), 200))
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	out := models[:0]
	for _, m := range models {
		if len(out) == 0 || out[len(out)-1].ID != m.ID {
			out = append(out, m)
		}
	}
	return out, nil
}

func parseModels(body []byte) ([]store.ModelInfo, error) {
	var payload struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("响应不是合法 JSON：%w", err)
	}
	models := make([]store.ModelInfo, 0, len(payload.Data))
	for _, item := range payload.Data {
		trimmed := bytes.TrimSpace(item)
		if len(trimmed) == 0 {
			continue
		}
		if trimmed[0] == '"' {
			var id string
			if json.Unmarshal(trimmed, &id) == nil && id != "" {
				models = append(models, store.ModelInfo{ID: id})
			}
			continue
		}
		var raw struct {
			ID                       string   `json:"id"`
			DisplayName              string   `json:"display_name"`
			MaxTokens                uint32   `json:"max_tokens"`
			MaxCompletionTokens      uint32   `json:"max_completion_tokens"`
			MaxOutputTokens          uint32   `json:"max_output_tokens"`
			ContextLength            uint32   `json:"context_length"`
			ContextWindow            uint32   `json:"context_window"`
			ReasoningLevels          []string `json:"reasoning_levels"`
			SupportedReasoningLevels []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
			InputModalities  []string `json:"input_modalities"`
			OutputModalities []string `json:"output_modalities"`
			Modalities       struct {
				Input  []string `json:"input"`
				Output []string `json:"output"`
			} `json:"modalities"`
			SupportedParameters []string `json:"supported_parameters"`
			ToolCall            bool     `json:"tool_call"`
			Pricing             struct {
				Prompt     any `json:"prompt"`
				Completion any `json:"completion"`
			} `json:"pricing"`
			TopProvider struct {
				MaxCompletionTokens uint32 `json:"max_completion_tokens"`
				ContextLength       uint32 `json:"context_length"`
			} `json:"top_provider"`
		}
		if err := json.Unmarshal(trimmed, &raw); err != nil || raw.ID == "" {
			continue
		}
		reasoning := raw.ReasoningLevels
		if len(reasoning) == 0 {
			for _, level := range raw.SupportedReasoningLevels {
				if level.Effort != "" {
					reasoning = append(reasoning, level.Effort)
				}
			}
		}
		input := raw.InputModalities
		output := raw.OutputModalities
		if len(input) == 0 {
			input = raw.Modalities.Input
		}
		if len(output) == 0 {
			output = raw.Modalities.Output
		}
		models = append(models, store.ModelInfo{
			ID:                    raw.ID,
			DisplayName:           raw.DisplayName,
			MaxTokens:             firstNonZero(raw.MaxTokens, raw.MaxOutputTokens, raw.MaxCompletionTokens, raw.TopProvider.MaxCompletionTokens),
			ContextWindow:         firstNonZero(raw.ContextLength, raw.ContextWindow, raw.TopProvider.ContextLength),
			ReasoningLevels:       reasoning,
			InputModalities:       input,
			OutputModalities:      output,
			SupportsTools:         raw.ToolCall || containsString(raw.SupportedParameters, "tools"),
			PriceInputPerMillion:  perMillion(raw.Pricing.Prompt),
			PriceOutputPerMillion: perMillion(raw.Pricing.Completion),
		})
	}
	return models, nil
}

func firstNonZero(values ...uint32) uint32 {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// perMillion turns a per-token price (string or number) into a price per
// million tokens, the unit the catalog shows.
func perMillion(value any) float64 {
	var number float64
	switch v := value.(type) {
	case float64:
		number = v
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		number = parsed
	default:
		return 0
	}
	return number * 1_000_000
}

// DeltaText is the content a stream event carries, per shape.
func DeltaText(api store.ApiFormat, value map[string]any) string {
	switch api {
	case store.APIOpenAIResponses:
		if kind, _ := value["type"].(string); kind != "response.output_text.delta" {
			return ""
		}
		text, _ := value["delta"].(string)
		return text
	case store.APIAnthropicMessage:
		if kind, _ := value["type"].(string); kind != "content_block_delta" {
			return ""
		}
		delta, _ := value["delta"].(map[string]any)
		if t, _ := delta["type"].(string); t != "text_delta" {
			return ""
		}
		text, _ := delta["text"].(string)
		return text
	default:
		return pathString(value, "choices", "0", "delta", "content")
	}
}

// ThinkingText is the reasoning a stream event carries, per shape.
func ThinkingText(api store.ApiFormat, value map[string]any) string {
	switch api {
	case store.APIOpenAIResponses:
		kind, _ := value["type"].(string)
		if kind != "response.reasoning_summary_text.delta" && kind != "response.reasoning_text.delta" {
			return ""
		}
		text, _ := value["delta"].(string)
		return text
	case store.APIAnthropicMessage:
		if kind, _ := value["type"].(string); kind != "content_block_delta" {
			return ""
		}
		delta, _ := value["delta"].(map[string]any)
		if t, _ := delta["type"].(string); t != "thinking_delta" {
			return ""
		}
		text, _ := delta["thinking"].(string)
		return text
	default:
		if text := pathString(value, "choices", "0", "delta", "reasoning_content"); text != "" {
			return text
		}
		return pathString(value, "choices", "0", "delta", "reasoning")
	}
}

// pathString walks maps and arrays by string keys/indexes.
func pathString(value map[string]any, path ...string) string {
	var current any = value
	for _, key := range path {
		switch node := current.(type) {
		case map[string]any:
			current = node[key]
		case []any:
			index := 0
			if _, err := fmt.Sscanf(key, "%d", &index); err != nil {
				return ""
			}
			if index < 0 || index >= len(node) {
				return ""
			}
			current = node[index]
		default:
			return ""
		}
	}
	text, _ := current.(string)
	return text
}

func isFinalEvent(api store.ApiFormat, value map[string]any) bool {
	kind, _ := value["type"].(string)
	switch api {
	case store.APIOpenAIResponses:
		return kind == "response.completed" || kind == "response.failed"
	case store.APIAnthropicMessage:
		return kind == "message_stop"
	}
	return false
}

func errorMessage(value map[string]any) string {
	errorValue, _ := value["error"].(map[string]any)
	if errorValue == nil {
		return ""
	}
	if message, _ := errorValue["message"].(string); message != "" {
		return message
	}
	if kind, _ := errorValue["type"].(string); kind != "" {
		return kind
	}
	return ""
}

type scannedLine struct {
	text string
	err  error
}

// readLines turns the response body into lines on a channel, so the main loop
// can enforce an idle timeout even while Read blocks.
func readLines(ctx context.Context, body io.Reader, out chan<- scannedLine) {
	defer close(out)
	reader := bufio.NewReaderSize(body, 64<<10)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimSuffix(line, "\n")
			select {
			case out <- scannedLine{text: line}:
			case <-ctx.Done():
				return
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				select {
				case out <- scannedLine{err: err}:
				case <-ctx.Done():
				}
			}
			return
		}
	}
}

// Stream runs one completion until it ends, fails, or ctx is cancelled.
func Stream(ctx context.Context, request ChatRequest, emit func(Event)) {
	client, err := newClient(request.Proxy, 0)
	if err != nil {
		emit(Event{Kind: EventError, Text: err.Error()})
		return
	}
	endpoint, body := buildRequest(request)
	payload, err := json.Marshal(body)
	if err != nil {
		emit(Event{Kind: EventError, Text: "无法编码请求：" + err.Error()})
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		emit(Event{Kind: EventError, Text: err.Error()})
		return
	}
	authorize(httpRequest, request.API, request.APIKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")

	// Waiting for headers is part of "the stream is silent".
	type outcome struct {
		resp *http.Response
		err  error
	}
	headerCh := make(chan outcome, 1)
	go func() {
		resp, doErr := client.Do(httpRequest)
		headerCh <- outcome{resp: resp, err: doErr}
	}()
	var resp *http.Response
	select {
	case o := <-headerCh:
		if o.err != nil {
			if ctx.Err() != nil {
				return
			}
			emit(Event{Kind: EventError, Text: fmt.Sprintf("请求 %s 失败：%s", endpoint, describe(o.err))})
			return
		}
		resp = o.resp
	case <-time.After(streamIdleTimeout):
		cancel()
		emit(Event{Kind: EventError, Text: fmt.Sprintf("连接超时：%d 秒内没有收到响应。", int(streamIdleTimeout.Seconds()))})
		return
	case <-ctx.Done():
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		emit(Event{Kind: EventError, Text: fmt.Sprintf("HTTP %s：%s", resp.Status, truncate(string(detail), 300))})
		return
	}

	lines := make(chan scannedLine, 64)
	go readLines(ctx, resp.Body, lines)
	timer := time.NewTimer(streamIdleTimeout)
	defer timer.Stop()
	var dataLines []string

	// flush parses one SSE event block; it reports whether the stream ended.
	flush := func() bool {
		if len(dataLines) == 0 {
			return false
		}
		payloads := dataLines
		dataLines = nil
		for _, data := range payloads {
			if data == "[DONE]" {
				emit(Event{Kind: EventDone})
				return true
			}
			var value map[string]any
			if err := json.Unmarshal([]byte(data), &value); err != nil {
				continue
			}
			if message := errorMessage(value); message != "" {
				emit(Event{Kind: EventError, Text: message})
				return true
			}
			if text := DeltaText(request.API, value); text != "" {
				emit(Event{Kind: EventDelta, Text: text})
			}
			if text := ThinkingText(request.API, value); text != "" {
				emit(Event{Kind: EventThinking, Text: text})
			}
			if isFinalEvent(request.API, value) {
				emit(Event{Kind: EventDone})
				return true
			}
		}
		return false
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			emit(Event{Kind: EventError, Text: fmt.Sprintf("连接超时：%d 秒没有收到新数据。", int(streamIdleTimeout.Seconds()))})
			return
		case line, ok := <-lines:
			if !ok {
				if !flush() {
					emit(Event{Kind: EventDone})
				}
				return
			}
			if line.err != nil {
				if ctx.Err() != nil {
					return
				}
				emit(Event{Kind: EventError, Text: "连接中断：" + describe(line.err)})
				return
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(streamIdleTimeout)
			text := strings.TrimSuffix(line.text, "\r")
			if text == "" {
				if flush() {
					return
				}
				continue
			}
			if strings.HasPrefix(text, ":") {
				continue
			}
			if strings.HasPrefix(text, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(text, "data:")))
			}
		}
	}
}
