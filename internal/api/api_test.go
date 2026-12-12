package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luzov/kiichat/internal/store"
)

func TestNormalizeBase(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":     "https://api.deepseek.com/v1",
		"https://api.deepseek.com/":    "https://api.deepseek.com/v1",
		"http://127.0.0.1:18080/v1/":   "http://127.0.0.1:18080/v1",
		"  http://host/openai/v1  ":    "http://host/openai/v1",
		"https://openrouter.ai/api/v1": "https://openrouter.ai/api/v1",
	}
	for raw, want := range cases {
		if got := NormalizeBase(raw); got != want {
			t.Errorf("NormalizeBase(%q) = %q, want %q", raw, got, want)
		}
	}
}

func requestFor(api store.ApiFormat, system string, temperature *float64, reasoning store.ReasoningEffort) ChatRequest {
	return ChatRequest{
		BaseURL:      "http://127.0.0.1:1",
		API:          api,
		Model:        "mock-mini",
		Messages:     []store.ChatMessage{{Role: store.RoleUser, Content: "你好"}},
		OutputCap:    4096,
		SystemPrompt: system,
		Temperature:  temperature,
		Reasoning:    reasoning,
		Proxy:        store.Proxy{Mode: store.ProxyNone},
	}
}

func TestChatCompletionsBody(t *testing.T) {
	temperature := 0.2
	url, body := buildRequest(requestFor(store.APIOpenAIChat, "简短回答。", &temperature, ""))
	if url != "http://127.0.0.1:1/v1/chat/completions" {
		t.Fatalf("url = %q", url)
	}
	if body["temperature"] != 0.2 || body["stream"] != true {
		t.Fatalf("body = %+v", body)
	}
	for _, key := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
		if _, ok := body[key]; ok {
			t.Fatalf("%s should not be pinned: %+v", key, body)
		}
	}
	messages := body["messages"].([]map[string]any)
	if len(messages) != 2 || messages[0]["role"] != "system" || messages[0]["content"] != "简短回答。" {
		t.Fatalf("messages = %+v", messages)
	}
	if messages[1]["role"] != "user" || messages[1]["content"] != "你好" {
		t.Fatalf("user = %+v", messages[1])
	}
}

func TestOutputLimitIsNotSentForChatOrResponses(t *testing.T) {
	for _, format := range []store.ApiFormat{store.APIOpenAIChat, store.APIOpenAIResponses} {
		req := requestFor(format, "", nil, "")
		req.Model = "o3-mini"
		_, body := buildRequest(req)
		for _, key := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
			if _, ok := body[key]; ok {
				t.Fatalf("%s sent for %s: %+v", key, format, body)
			}
		}
	}
}

func TestResponsesBody(t *testing.T) {
	temperature := 0.2
	_, body := buildRequest(requestFor(store.APIOpenAIResponses, "简短回答。", &temperature, ""))
	if body["instructions"] != "简短回答。" {
		t.Fatalf("body = %+v", body)
	}
	if _, ok := body["max_output_tokens"]; ok {
		t.Fatalf("max_output_tokens present: %+v", body)
	}
	input := body["input"].([]map[string]any)
	if len(input) != 1 || input[0]["role"] != "user" {
		t.Fatalf("input = %+v", input)
	}
}

func TestAnthropicBodyAndTemperatureClamp(t *testing.T) {
	temperature := 1.7
	_, body := buildRequest(requestFor(store.APIAnthropicMessage, "简短回答。", &temperature, ""))
	if body["system"] != "简短回答。" || body["max_tokens"] != uint32(4096) {
		t.Fatalf("body = %+v", body)
	}
	if body["temperature"] != 1.0 {
		t.Fatalf("temperature = %v", body["temperature"])
	}
	messages := body["messages"].([]map[string]any)
	if len(messages) != 1 || messages[0]["role"] != "user" || messages[0]["content"] != "你好" {
		t.Fatalf("messages = %+v", messages)
	}
}

func TestReasoningEffortMapsPerShape(t *testing.T) {
	for _, format := range store.APIFormats {
		temperature := 0.2
		_, body := buildRequest(requestFor(format, "", &temperature, store.ReasoningHigh))
		switch format {
		case store.APIOpenAIChat:
			if body["reasoning_effort"] != "high" || body["temperature"] != 0.2 {
				t.Fatalf("chat body = %+v", body)
			}
		case store.APIOpenAIResponses:
			reasoning := body["reasoning"].(map[string]any)
			if reasoning["effort"] != "high" {
				t.Fatalf("responses body = %+v", body)
			}
		case store.APIAnthropicMessage:
			thinking := body["thinking"].(map[string]any)
			if thinking["type"] != "enabled" || thinking["budget_tokens"] != uint32(8192) {
				t.Fatalf("thinking = %+v", thinking)
			}
			if body["max_tokens"] != uint32(9216) {
				t.Fatalf("max tokens = %v", body["max_tokens"])
			}
			if _, ok := body["temperature"]; ok {
				t.Fatalf("temperature sent with thinking: %+v", body)
			}
		}
	}
}

func TestEmptySystemAndTemperatureStayAbsent(t *testing.T) {
	for _, format := range store.APIFormats {
		_, body := buildRequest(requestFor(format, "  \n ", nil, ""))
		for _, key := range []string{"temperature", "instructions", "system", "reasoning", "reasoning_effort", "thinking"} {
			if _, ok := body[key]; ok {
				t.Fatalf("%s present for %s: %+v", key, format, body)
			}
		}
	}
}

func TestSystemMessagesMergeOnce(t *testing.T) {
	req := requestFor(store.APIOpenAIChat, "新设定", nil, "")
	req.Messages = []store.ChatMessage{
		{Role: store.RoleSystem, Content: "旧设定"},
		{Role: store.RoleUser, Content: "你好"},
	}
	_, body := buildRequest(req)
	messages := body["messages"].([]map[string]any)
	if len(messages) != 2 || messages[0]["content"] != "新设定\n\n旧设定" {
		t.Fatalf("messages = %+v", messages)
	}
}

func TestDeltaExtraction(t *testing.T) {
	chat := map[string]any{"choices": []any{
		map[string]any{"delta": map[string]any{"content": "答", "reasoning_content": "想"}},
	}}
	if got := DeltaText(store.APIOpenAIChat, chat); got != "答" {
		t.Fatalf("chat delta = %q", got)
	}
	if got := ThinkingText(store.APIOpenAIChat, chat); got != "想" {
		t.Fatalf("chat thinking = %q", got)
	}
	responses := map[string]any{"type": "response.output_text.delta", "delta": "答"}
	if got := DeltaText(store.APIOpenAIResponses, responses); got != "答" {
		t.Fatalf("responses delta = %q", got)
	}
	thinking := map[string]any{"type": "response.reasoning_summary_text.delta", "delta": "想"}
	if got := ThinkingText(store.APIOpenAIResponses, thinking); got != "想" {
		t.Fatalf("responses thinking = %q", got)
	}
	text := map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": "答"}}
	if got := DeltaText(store.APIAnthropicMessage, text); got != "答" {
		t.Fatalf("anthropic delta = %q", got)
	}
	anthropicThinking := map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "thinking_delta", "thinking": "想"}}
	if got := ThinkingText(store.APIAnthropicMessage, anthropicThinking); got != "想" {
		t.Fatalf("anthropic thinking = %q", got)
	}
}

func TestParseModelsAliases(t *testing.T) {
	body := []byte(`{"data":[
		{
			"id":"a","display_name":"Model A","context_length":128000,"max_output_tokens":4096,
			"reasoning_levels":["low","high"],
			"modalities":{"input":["text","image"],"output":["text"]},
			"supported_parameters":["tools"],
			"pricing":{"prompt":"0.00000015","completion":"0.0000006"}
		},
		{"id":"b","top_provider":{"context_length":8000,"max_completion_tokens":2048}},
		"legacy"
	]}`)
	models, err := parseModels(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 {
		t.Fatalf("models = %+v", models)
	}
	if models[0].MaxTokens != 4096 || models[0].ContextWindow != 128000 {
		t.Fatalf("a = %+v", models[0])
	}
	if models[0].DisplayName != "Model A" || len(models[0].ReasoningLevels) != 2 {
		t.Fatalf("a params = %+v", models[0])
	}
	if !models[0].SupportsTools || models[0].PriceInputPerMillion != 0.15 || models[0].PriceOutputPerMillion != 0.6 {
		t.Fatalf("a metadata = %+v", models[0])
	}
	if len(models[0].InputModalities) != 2 || models[0].InputModalities[1] != "image" {
		t.Fatalf("a modalities = %+v", models[0])
	}
	if models[1].MaxTokens != 2048 || models[1].ContextWindow != 8000 {
		t.Fatalf("b = %+v", models[1])
	}
	if models[2].ID != "legacy" {
		t.Fatalf("c = %+v", models[2])
	}
}

func TestStreamChatCompletions(t *testing.T) {
	var path, auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\",\"reasoning_content\":\"想\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	var events []Event
	Stream(context.Background(), ChatRequest{
		BaseURL:   server.URL,
		APIKey:    "sk-test",
		API:       store.APIOpenAIChat,
		Model:     "mock-mini",
		Messages:  []store.ChatMessage{{Role: store.RoleUser, Content: "hi"}},
		OutputCap: 100,
		Proxy:     store.Proxy{Mode: store.ProxyNone},
	}, func(event Event) { events = append(events, event) })

	if path != "/v1/chat/completions" {
		t.Fatalf("path = %q", path)
	}
	if auth != "Bearer sk-test" {
		t.Fatalf("auth = %q", auth)
	}
	if len(events) != 4 {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Kind != EventDelta || events[0].Text != "你" {
		t.Fatalf("first = %+v", events[0])
	}
	if events[1].Kind != EventDelta || events[1].Text != "好" {
		t.Fatalf("second = %+v", events[1])
	}
	if events[2].Kind != EventThinking || events[2].Text != "想" {
		t.Fatalf("third = %+v", events[2])
	}
	if events[3].Kind != EventDone {
		t.Fatalf("last = %+v", events[3])
	}
}

func TestStreamAnthropicAddsVersionAndThinking(t *testing.T) {
	var version, key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version = r.Header.Get("anthropic-version")
		key = r.Header.Get("x-api-key")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"想\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer server.Close()

	var kinds []EventKind
	Stream(context.Background(), ChatRequest{
		BaseURL:   server.URL,
		APIKey:    "sk-ant",
		API:       store.APIAnthropicMessage,
		Model:     "claude",
		Messages:  []store.ChatMessage{{Role: store.RoleUser, Content: "hi"}},
		OutputCap: 100,
		Proxy:     store.Proxy{Mode: store.ProxyNone},
	}, func(event Event) { kinds = append(kinds, event.Kind) })

	if version != anthropicVersion || key != "sk-ant" {
		t.Fatalf("headers = %q / %q", version, key)
	}
	if len(kinds) != 2 || kinds[0] != EventThinking || kinds[1] != EventDone {
		t.Fatalf("kinds = %+v", kinds)
	}
}

func TestStreamHTTPErrorBecomesEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer server.Close()
	var got *Event
	Stream(context.Background(), ChatRequest{
		BaseURL:  server.URL,
		API:      store.APIOpenAIChat,
		Model:    "m",
		Messages: []store.ChatMessage{{Role: store.RoleUser, Content: "hi"}},
		Proxy:    store.Proxy{Mode: store.ProxyNone},
	}, func(event Event) { e := event; got = &e })
	if got == nil || got.Kind != EventError || !strings.Contains(got.Text, "401") {
		t.Fatalf("event = %+v", got)
	}
}

func TestFetchModelsAuthAndLimits(t *testing.T) {
	var auth, version string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		auth = r.Header.Get("x-api-key")
		version = r.Header.Get("anthropic-version")
		fmt.Fprint(w, `{"data":[{"id":"claude","max_output_tokens":8192,"context_window":200000}]}`)
	}))
	defer server.Close()
	models, err := FetchModels(context.Background(), server.URL, "sk-ant", store.APIAnthropicMessage, store.Proxy{Mode: store.ProxyNone})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "sk-ant" || version != anthropicVersion {
		t.Fatalf("headers = %q / %q", auth, version)
	}
	if len(models) != 1 || models[0].MaxTokens != 8192 || models[0].ContextWindow != 200000 {
		t.Fatalf("models = %+v", models)
	}
}

func TestFetchModelsRequiresData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	if _, err := FetchModels(context.Background(), server.URL, "", store.APIOpenAIChat, store.Proxy{Mode: store.ProxyNone}); err == nil {
		t.Fatal("empty catalog did not fail")
	}
}

func TestRequestBodyIsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var parsed map[string]any
		if err := json.Unmarshal(body, &parsed); err != nil {
			t.Errorf("request body: %v", err)
		}
		if parsed["stream"] != true {
			t.Errorf("stream = %v", parsed["stream"])
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	Stream(context.Background(), ChatRequest{
		BaseURL:  server.URL,
		API:      store.APIOpenAIChat,
		Model:    "m",
		Messages: []store.ChatMessage{{Role: store.RoleUser, Content: "hi"}},
		Proxy:    store.Proxy{Mode: store.ProxyNone},
	}, func(Event) {})
}
