package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/luzov/kiichat/internal/store"
)

// Detection is what a protocol probe learned about a provider.
type Detection struct {
	API    store.ApiFormat
	Models []store.ModelInfo
	// Note says how the shape was chosen, for the settings status line.
	Note string
}

// Detect finds the request shape a provider speaks and, as a side effect,
// reads its model catalog.
//
// Bearer access to /models means an OpenAI-like endpoint; x-api-key plus
// anthropic-version means Messages. When both are possible, a one-token
// request tells Chat Completions and Responses apart. Chat is preferred, as
// it is what almost every compatible vendor (and Magpie) speaks.
func Detect(ctx context.Context, baseURL, apiKey string, proxy store.Proxy) (Detection, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return Detection{}, fmt.Errorf("Base URL 不能为空")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	client, err := newClient(proxy, 45*time.Second)
	if err != nil {
		return Detection{}, err
	}
	endpoint := NormalizeBase(baseURL) + "/models"

	openAI, openAIStatus, openAIDetail := probeModels(ctx, client, endpoint, apiKey, store.APIOpenAIChat)
	anthropic, anthropicStatus, anthropicDetail := probeModels(ctx, client, endpoint, apiKey, store.APIAnthropicMessage)

	if !openAI.ok && !anthropic.ok {
		return Detection{}, fmt.Errorf(
			"无法连接或鉴权失败（Bearer %s；x-api-key %s）%s",
			statusText(openAIStatus), statusText(anthropicStatus), firstDetail(openAIDetail, anthropicDetail),
		)
	}
	if anthropic.ok && !openAI.ok {
		return Detection{
			API:    store.APIAnthropicMessage,
			Models: anthropic.models,
			Note:   "x-api-key 可访问模型列表，判定为 Anthropic Messages",
		}, nil
	}

	models := openAI.models
	if len(models) == 0 {
		return Detection{
			API:    store.APIOpenAIChat,
			Models: models,
			Note:   "模型列表为空，默认使用 OpenAI Chat Completions",
		}, nil
	}
	model := models[0].ID

	chatStatus, _, chatOK := probeEndpoint(ctx, client, NormalizeBase(baseURL)+"/chat/completions", apiKey, map[string]any{
		"model":    model,
		"messages": []map[string]any{{"role": "user", "content": "ping"}},
		"stream":   false,
	})
	if chatOK {
		return Detection{API: store.APIOpenAIChat, Models: models, Note: "chat/completions 可用，判定为 OpenAI Chat Completions"}, nil
	}

	responsesStatus, _, responsesOK := probeEndpoint(ctx, client, NormalizeBase(baseURL)+"/responses", apiKey, map[string]any{
		"model":             model,
		"input":             []map[string]any{{"role": "user", "content": []map[string]any{{"type": "input_text", "text": "ping"}}}},
		"max_output_tokens": 16,
		"stream":            false,
	})
	if responsesOK {
		return Detection{API: store.APIOpenAIResponses, Models: models, Note: "responses 可用、chat/completions 不可用，判定为 OpenAI Responses"}, nil
	}

	return Detection{
		API:    store.APIOpenAIChat,
		Models: models,
		Note: fmt.Sprintf(
			"两个接口都未确认（chat %s；responses %s），默认 Chat Completions",
			statusText(chatStatus), statusText(responsesStatus),
		),
	}, nil
}

type modelProbe struct {
	ok     bool
	models []store.ModelInfo
}

func probeModels(ctx context.Context, client *http.Client, endpoint, apiKey string, format store.ApiFormat) (modelProbe, int, string) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return modelProbe{}, 0, err.Error()
	}
	authorize(request, format, apiKey)
	response, err := client.Do(request)
	if err != nil {
		return modelProbe{}, 0, describe(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return modelProbe{}, response.StatusCode, truncate(string(body), 200)
	}
	models, err := parseModels(body)
	if err != nil {
		// The endpoint authenticated; a catalog parse failure should not
		// hide that.
		return modelProbe{ok: true}, response.StatusCode, ""
	}
	return modelProbe{ok: true, models: models}, response.StatusCode, ""
}

func probeEndpoint(ctx context.Context, client *http.Client, url, apiKey string, body map[string]any) (int, string, bool) {
	payload, err := json.Marshal(body)
	if err != nil {
		return 0, err.Error(), false
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, err.Error(), false
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	authorize(request, store.APIOpenAIChat, apiKey)
	response, err := client.Do(request)
	if err != nil {
		return 0, describe(err), false
	}
	defer response.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return response.StatusCode, truncate(string(detail), 240), endpointUsable(response.StatusCode, string(detail))
}

// endpointUsable tells "this route exists, the request was refused" from
// "there is no such route". A 4xx about the model or a parameter still
// means the route exists.
func endpointUsable(status int, body string) bool {
	if status >= 200 && status < 300 {
		return true
	}
	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		return false
	}
	lower := strings.ToLower(body)
	for _, phrase := range []string{"not found", "unknown endpoint", "unsupported endpoint", "no such endpoint", "no route"} {
		if strings.Contains(lower, phrase) {
			return false
		}
	}
	return status != 0
}

func statusText(status int) string {
	if status == 0 {
		return "连接失败"
	}
	return fmt.Sprintf("HTTP %d", status)
}

func firstDetail(details ...string) string {
	for _, detail := range details {
		if strings.TrimSpace(detail) != "" {
			return "：" + detail
		}
	}
	return ""
}
