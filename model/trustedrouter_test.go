// Copyright 2026 The OpenAgent Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package model

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"
)

func newTestTrustedRouterProvider(t *testing.T, subType string, handler http.HandlerFunc) *TrustedRouterProvider {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	p, err := NewTrustedRouterProvider(subType, "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewTrustedRouterProvider(%q) error: %v", subType, err)
	}
	p.baseURL = server.URL + "/v1"
	return p
}

func TestGetModelProviderTrustedRouter(t *testing.T) {
	p, err := GetModelProvider("TrustedRouter", "deepseek/deepseek-v4-flash", "", "test-key", "", 0.7, 1.0, 0, 0, 0, "", "", "", 0, 0, "USD", false)
	if err != nil {
		t.Fatalf("GetModelProvider(TrustedRouter) error: %v", err)
	}
	if p == nil {
		t.Fatalf("GetModelProvider(TrustedRouter) returned nil provider")
	}
	if !strings.Contains(p.GetPricing(), "https://trustedrouter.com/models") {
		t.Errorf("GetPricing() missing TrustedRouter pricing URL")
	}
}

func TestTrustedRouterChatRequest(t *testing.T) {
	p := newTestTrustedRouterProvider(t, "deepseek/deepseek-v4-flash", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		for name, want := range map[string]string{
			"Authorization": "Bearer test-key",
			"HTTP-Referer":  "https://openagentai.org",
			"X-Title":       "OpenAgent",
		} {
			if got := r.Header.Get(name); got != want {
				t.Errorf("header %s = %q, want %q", name, got, want)
			}
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"deepseek/deepseek-v4-flash"`) {
			t.Errorf("request body has the wrong model: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":"hi"}}]}`)
	})

	resp, err := p.getClient().CreateChatCompletion(context.Background(), openai.ChatCompletionRequest{
		Model:    p.subType,
		Messages: []openai.ChatCompletionMessage{{Role: openai.ChatMessageRoleUser, Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("CreateChatCompletion() error: %v", err)
	}
	if got := resp.Choices[0].Message.Content; got != "hi" {
		t.Errorf("content = %q, want hi", got)
	}
}

func TestTrustedRouterListModels(t *testing.T) {
	p := newTestTrustedRouterProvider(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q, want /v1/models", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[
			{"id":"deepseek/deepseek-v4-flash","name":"DeepSeek: DeepSeek V4 Flash 0423","created":0,"context_length":1048576,"pricing":{"prompt":"0.00000009495","completion":"0.0000001899"}},
			{"id":"anthropic/claude-sonnet-5.6","name":"Anthropic: Claude Sonnet 5.6","created":0,"context_length":1000000,"pricing":{"prompt":"0.00000211","completion":"0.00001055"}}
		]}`)
	})

	models, err := p.ListModels()
	if err != nil {
		t.Fatalf("ListModels() error: %v", err)
	}
	want := []string{"deepseek/deepseek-v4-flash", "anthropic/claude-sonnet-5.6"}
	if !reflect.DeepEqual(models, want) {
		t.Errorf("ListModels() = %v, want %v", models, want)
	}
}

func TestTrustedRouterCalculatePrice(t *testing.T) {
	for model, want := range map[string]float64{
		"anthropic/claude-sonnet-5.6": 0.00211 + 0.01055,
		"custom/unlisted-model":       0,
	} {
		p, err := NewTrustedRouterProvider(model, "test-key", 1.0, 1.0)
		if err != nil {
			t.Fatalf("NewTrustedRouterProvider(%q) error: %v", model, err)
		}
		r := &ModelResult{PromptTokenCount: 1000, ResponseTokenCount: 1000, TotalTokenCount: 2000}
		if err := p.calculatePrice(r, "en"); err != nil {
			t.Errorf("calculatePrice(%q) error: %v", model, err)
		}
		if diff := r.TotalPrice - want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("calculatePrice(%q) totalPrice = %v, want %v", model, r.TotalPrice, want)
		}
		if r.Currency != "USD" {
			t.Errorf("calculatePrice(%q) currency = %q, want USD", model, r.Currency)
		}
	}
}
