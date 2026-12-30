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
	"net/http"
	"slices"
	"testing"
)

func TestXinduDiscoveryUsesOnlyItsConfiguredKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unrelated")
	calls := 0
	mockCatalog(t, func(req *http.Request) string {
		calls++
		if req.URL.String() != "https://xindu.xyz/v1/models" || req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("unexpected Xindu discovery endpoint or credentials")
		}
		return `{"data":[{"id":"claude-opus-5-6"},{"id":"gemini-4-argon"}]}`
	})
	provider := func(key string) (ModelProvider, error) {
		return GetModelProvider("Xindu", "gpt-6.3-astra", "", key, "unrelated", 0, 0, 0, 0, 0,
			"https://ignored.invalid/v1", "", "", 0, 0, "USD", false)
	}
	for _, key := range []string{"", "   ", "***"} {
		if p, err := provider(key); err == nil || p != nil {
			t.Fatal("missing or masked key was accepted")
		}
	}
	p, err := provider("  test-key  ")
	if err != nil || calls != 0 {
		t.Fatalf("registration must be offline: %v, %d calls", err, calls)
	}
	models, err := p.ListModels()
	if err != nil || calls != 1 || !slices.Equal(models, []string{"claude-opus-5-6", "gemini-4-argon"}) {
		t.Fatalf("unexpected Xindu discovery result: %v, %v, %d calls", models, err, calls)
	}
}

func TestXinduUsesCompatibleChatAndConfiguredPrices(t *testing.T) {
	p, err := NewXinduProvider("gpt-6.3-astra", "test-key", 0, 0, 0, 0, 1, 2, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if p.typ != "Custom-think" || p.providerUrl != "https://xindu.xyz/v1" ||
		p.compatibleProvider != "gpt-6.3-astra" || getOpenAiModelType(p.compatibleProvider) != "Chat" {
		t.Fatal("expected the selected model on the compatible chat endpoint")
	}
	result := &ModelResult{PromptTokenCount: 1000, ResponseTokenCount: 500}
	if err := p.CalculatePrice(result, "en"); err != nil || result.TotalPrice != 2 || result.Currency != "EUR" {
		t.Fatalf("configured rates were not applied: %+v, %v", result, err)
	}
}
