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

func TestGetModelProviderAigrow(t *testing.T) {
	p, err := GetModelProvider(
		"AIGROW",
		"claude-haiku-5.5",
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
		t.Fatalf("GetModelProvider(AIGROW) error: %v", err)
	}
	if p == nil {
		t.Fatalf("GetModelProvider(AIGROW) returned nil provider")
	}
	if !strings.Contains(p.GetPricing(), "https://aigrow.gg/ai-api") {
		t.Errorf("GetPricing() missing AIGROW pricing URL")
	}
}

func TestAigrowCalculatePrice(t *testing.T) {
	knownModels := []string{
		"claude-haiku-5.5",
		"claude-sonnet-5.6",
		"claude-sonnet-5.5",
		"claude-opus-5.6",
		"gpt-6.1-sol",
		"gpt-6.2-astra",
		"gpt-6.3-astra",
		"gemini-4-argon",
		"kimi-k3.1-pro",
	}

	for _, m := range knownModels {
		p, err := NewAigrowProvider(m, "test-key", 1.0, 1.0)
		if err != nil {
			t.Fatalf("NewAigrowProvider(%q) error: %v", m, err)
		}
		r := &ModelResult{PromptTokenCount: 1000, ResponseTokenCount: 1000, TotalTokenCount: 2000}
		if err := p.calculatePrice(r, "en"); err != nil {
			t.Errorf("calculatePrice(%q) error: %v", m, err)
		}
		if r.TotalPrice <= 0 {
			t.Errorf("calculatePrice(%q) totalPrice = %v, want > 0", m, r.TotalPrice)
		}
		if r.Currency != "USD" {
			t.Errorf("calculatePrice(%q) currency = %q, want USD", m, r.Currency)
		}
	}

	unknownProvider, err := NewAigrowProvider("custom/unlisted-model", "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewAigrowProvider(unlisted) error: %v", err)
	}
	r := &ModelResult{PromptTokenCount: 1000, ResponseTokenCount: 1000, TotalTokenCount: 2000}
	if err := unknownProvider.calculatePrice(r, "en"); err != nil {
		t.Errorf("calculatePrice(unlisted) error: %v", err)
	}
	if r.TotalPrice != 0 {
		t.Errorf("calculatePrice(unlisted) totalPrice = %v, want 0", r.TotalPrice)
	}
	if r.Currency != "USD" {
		t.Errorf("calculatePrice(unlisted) currency = %q, want USD", r.Currency)
	}
}

func TestAigrowLongPromptPrice(t *testing.T) {
	p, err := NewAigrowProvider("claude-haiku-5.5", "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewAigrowProvider() error: %v", err)
	}
	price := func(promptTokens int) float64 {
		r := &ModelResult{PromptTokenCount: promptTokens}
		if err := p.calculatePrice(r, "en"); err != nil {
			t.Fatalf("calculatePrice(%d) error: %v", promptTokens, err)
		}
		return r.TotalPrice
	}
	if short, long := price(100000), price(200000); long <= 2*short {
		t.Errorf("price of a 200K prompt = %v, want more than twice the 100K price %v", long, short)
	}
}

func TestAigrowSamplingParameters(t *testing.T) {
	tests := map[string][2]float32{
		"claude-haiku-5.5":  {0.7, 0},
		"gpt-6.1-sol":       {0.7, 0.9},
		"claude-opus-5.6":   {0, 0},
		"claude-sonnet-5.6": {0, 0},
	}
	for subType, want := range tests {
		p, err := NewAigrowProvider(subType, "test-key", 0.7, 0.9)
		if err != nil {
			t.Fatalf("NewAigrowProvider(%q) error: %v", subType, err)
		}
		if temperature, topP := p.getSamplingParameters(); temperature != want[0] || topP != want[1] {
			t.Errorf("getSamplingParameters(%q) = %v, %v, want %v, %v", subType, temperature, topP, want[0], want[1])
		}
	}
}
