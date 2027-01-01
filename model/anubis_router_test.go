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
	"strings"
	"testing"
)

func TestGetModelProviderAnubisRouter(t *testing.T) {
	p, err := GetModelProvider(
		"Anubis Router",
		"google/gemini-3.8-flash",
		"",
		"test-key",
		"",
		0.7,
		1.0,
		0,
		0,
		0,
		"",
		"",
		"",
		0,
		0,
		"USD",
		false,
	)
	if err != nil {
		t.Fatalf("GetModelProvider(Anubis Router) error: %v", err)
	}
	if p == nil {
		t.Fatalf("GetModelProvider(Anubis Router) returned nil provider")
	}
	if !strings.Contains(p.GetPricing(), "https://anubisrouter.com/models") {
		t.Errorf("GetPricing() missing Anubis Router pricing URL")
	}
}

func TestAnubisRouterCalculatePrice(t *testing.T) {
	price := func(subType string, promptTokens int, responseTokens int) float64 {
		p, err := NewAnubisRouterProvider(subType, "test-key", 1.0, 1.0)
		if err != nil {
			t.Fatalf("NewAnubisRouterProvider(%q) error: %v", subType, err)
		}
		r := &ModelResult{PromptTokenCount: promptTokens, ResponseTokenCount: responseTokens, TotalTokenCount: promptTokens + responseTokens}
		if err := p.calculatePrice(r, "en"); err != nil {
			t.Fatalf("calculatePrice(%q) error: %v", subType, err)
		}
		if r.Currency != "USD" {
			t.Errorf("calculatePrice(%q) currency = %q, want USD", subType, r.Currency)
		}
		return r.TotalPrice
	}

	perToken := map[string]float64{
		"google/gemini-3.8-flash":  0.001350,
		"google/gemini-4-hydrogen": 0.002860,
		"z-ai/glm-5.3-flash":       0.000466,
	}
	for subType, want := range perToken {
		if got := price(subType, 1000, 1000); got != want {
			t.Errorf("price of %q for 1K + 1K tokens = %v, want %v", subType, got, want)
		}
	}

	perCall := map[string]float64{
		"anthropic/claude-haiku-5.5":  0.002625,
		"anthropic/claude-sonnet-5.5": 0.022500,
		"openai/gpt-6.1-sol":          0.022500,
		"qwen/qwen3.8-flash":          0.002709,
	}
	for subType, want := range perCall {
		if short, long := price(subType, 10, 10), price(subType, 50000, 2000); short != want || long != want {
			t.Errorf("price of %q = %v and %v, want %v whatever the tokens", subType, short, long, want)
		}
	}

	if got := price("custom/unlisted-model", 1000, 1000); got != 0 {
		t.Errorf("price of an unlisted model = %v, want 0", got)
	}
}

func TestAnubisRouterSamplingParameters(t *testing.T) {
	tests := map[string][2]float32{
		"google/gemini-3.8-flash":     {0.7, 0.9},
		"openai/gpt-6.1-sol":          {0.7, 0.9},
		"anthropic/claude-sonnet-5.5": {0, 0},
	}
	for subType, want := range tests {
		p, err := NewAnubisRouterProvider(subType, "test-key", 0.7, 0.9)
		if err != nil {
			t.Fatalf("NewAnubisRouterProvider(%q) error: %v", subType, err)
		}
		if temperature, topP := p.getSamplingParameters(); temperature != want[0] || topP != want[1] {
			t.Errorf("getSamplingParameters(%q) = %v, %v, want %v, %v", subType, temperature, topP, want[0], want[1])
		}
	}
}
