package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luzov/kiichat/internal/store"
)

func TestDetectChatCompletions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer test-key" {
				http.Error(w, "no bearer", http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
		case "/v1/chat/completions":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	detection, err := Detect(context.Background(), server.URL, "test-key", store.Proxy{Mode: store.ProxyNone})
	if err != nil {
		t.Fatal(err)
	}
	if detection.API != store.APIOpenAIChat || len(detection.Models) != 1 {
		t.Fatalf("detection = %+v", detection)
	}
}

func TestDetectResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer test-key" {
				http.Error(w, "no bearer", http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
		case "/v1/chat/completions":
			http.NotFound(w, r)
		case "/v1/responses":
			fmt.Fprint(w, `{"output":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	detection, err := Detect(context.Background(), server.URL, "test-key", store.Proxy{Mode: store.ProxyNone})
	if err != nil {
		t.Fatal(err)
	}
	if detection.API != store.APIOpenAIResponses {
		t.Fatalf("detection = %+v", detection)
	}
}

func TestDetectAnthropic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-api-key") == "test-key" && r.Header.Get("anthropic-version") == anthropicVersion {
			fmt.Fprint(w, `{"data":[{"id":"claude"}]}`)
			return
		}
		http.Error(w, "no anthropic key", http.StatusUnauthorized)
	}))
	defer server.Close()
	detection, err := Detect(context.Background(), server.URL, "test-key", store.Proxy{Mode: store.ProxyNone})
	if err != nil {
		t.Fatal(err)
	}
	if detection.API != store.APIAnthropicMessage || len(detection.Models) != 1 {
		t.Fatalf("detection = %+v", detection)
	}
}

func TestDetectRefusesBadAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	}))
	defer server.Close()
	if _, err := Detect(context.Background(), server.URL, "bad", store.Proxy{Mode: store.ProxyNone}); err == nil {
		t.Fatal("detection accepted a bad key")
	}
}
