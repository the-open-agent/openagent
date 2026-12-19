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

func TestGetModelProviderInferenceNet(t *testing.T) {
	p, err := GetModelProvider(
		"Inference.net",
		"deepseek-v4.1-flash-1017",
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
		t.Fatalf("GetModelProvider(Inference.net) error: %v", err)
	}
	if p == nil {
		t.Fatalf("GetModelProvider(Inference.net) returned nil provider")
	}
	if !strings.Contains(p.GetPricing(), "https://inference.net/models") {
		t.Errorf("GetPricing() missing inference.net pricing URL")
	}
}

func TestInferenceNetCalculatePrice(t *testing.T) {
	knownModels := []string{
		"kimi-k3.1-pro-cyber",
		"moonshotai/kimi-k3.1-pro",
		"deepseek-v4.1-flash-1017-cyber",
		"deepseek-v4.1-flash-1017",
		"deepseek-v4.1-flash",
		"glm-5.3",
		"glm-5.3-flash",
		"inference-net/schematron-v2-turbo",
	}

	for _, m := range knownModels {
		p, err := NewInferenceNetProvider(m, "test-key", 1.0, 1.0)
		if err != nil {
			t.Fatalf("NewInferenceNetProvider(%q) error: %v", m, err)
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

	unknownProvider, err := NewInferenceNetProvider("custom/unlisted-model", "test-key", 1.0, 1.0)
	if err != nil {
		t.Fatalf("NewInferenceNetProvider(unlisted) error: %v", err)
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
