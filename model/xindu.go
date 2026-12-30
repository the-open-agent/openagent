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
	"errors"
	"strings"
)

const xinduBaseURL = "https://xindu.xyz/v1"

// Xindu uses the same Chat Completions transport and administrator-supplied
// prices as an OpenAI Compatible provider, with a fixed API origin.
type XinduProvider struct {
	*LocalModelProvider
}

func NewXinduProvider(model, apiKey string, temperature, topP, frequencyPenalty, presencePenalty float32, inputPrice, outputPrice float64, currency string) (*XinduProvider, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || apiKey == "***" {
		return nil, errors.New("Xindu requires an API key")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-6.3-astra"
	}
	client, err := NewLocalModelProvider("Custom-think", "custom-model", apiKey, temperature, topP, frequencyPenalty, presencePenalty, xinduBaseURL, model, inputPrice, outputPrice, currency)
	if err != nil {
		return nil, err
	}
	return &XinduProvider{LocalModelProvider: client}, nil
}

func (p *XinduProvider) GetPricing() string {
	return "Configure input and output prices per 1K tokens in the provider settings."
}

func (p *XinduProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("xindu", p.secretKey, xinduBaseURL)
}
