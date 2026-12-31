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

func TestGetModelProviderQuickSilverPro(t *testing.T) {
	p, err := GetModelProvider(
		"QuickSilver Pro",
		"deepseek-v4.1-flash-1214",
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
		t.Fatalf("GetModelProvider(QuickSilver Pro) error: %v", err)
	}
	if p == nil {
		t.Fatalf("GetModelProvider(QuickSilver Pro) returned nil provider")
	}
	if !strings.Contains(p.GetPricing(), "https://quicksilverpro.io/pricing/") {
		t.Errorf("GetPricing() missing QuickSilver Pro pricing URL")
	}
}

func TestQuickSilverProCalculatePrice(t *testing.T) {
	knownModels := []string{
		"deepseek-v4.1-flash-1214",
		"glm-5.4",
		"gpt-6.2-sol",
		"kimi-k3.1-pro",
		"qwen4-max",
		"qwen4-35b-a3b",
	}

	for _, m := range knownModels {
		p, err := NewQuickSilverProProvider(m, "test-key", 1.0, 1.0)
		if err != nil {
			t.Fatalf("NewQuickSilverProProvider(%q) error: %v", m, err)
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

	unknownProvider, err := NewQuickSilverProProvider("custom/unlisted-model", "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewQuickSilverProProvider(unlisted) error: %v", err)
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

func TestQuickSilverProLongPromptPrice(t *testing.T) {
	p, err := NewQuickSilverProProvider("gpt-6.2-sol", "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewQuickSilverProProvider() error: %v", err)
	}
	for promptTokens, want := range map[int]float64{200000: 0.41, 300000: 1.215} {
		r := &ModelResult{PromptTokenCount: promptTokens, ResponseTokenCount: 1000}
		if err := p.calculatePrice(r, "en"); err != nil {
			t.Fatalf("calculatePrice(%d) error: %v", promptTokens, err)
		}
		if r.TotalPrice != want {
			t.Errorf("calculatePrice(%d) totalPrice = %v, want %v", promptTokens, r.TotalPrice, want)
		}
	}
}
