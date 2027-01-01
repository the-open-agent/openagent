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
	"io"
	"strings"
)

const anubisRouterBaseURL = "https://api.anubisrouter.com/v1"

type AnubisRouterProvider struct {
	subType     string
	apiKey      string
	temperature float32
	topP        float32
}

func NewAnubisRouterProvider(subType string, apiKey string, temperature float32, topP float32) (*AnubisRouterProvider, error) {
	return &AnubisRouterProvider{
		subType:     subType,
		apiKey:      apiKey,
		temperature: temperature,
		topP:        topP,
	}, nil
}

func (p *AnubisRouterProvider) GetPricing() string {
	return `URL:
https://anubisrouter.com/models

| Model  | sub-type                    | Input Price per 1K tokens | Output Price per 1K tokens |
|--------|-----------------------------|---------------------------|----------------------------|
| Gemini | google/gemini-3.8-flash     | 0.000225 USD/1,000 tokens | 0.001125 USD/1,000 tokens  |
| Gemini | google/gemini-4-hydrogen    | 0.000480 USD/1,000 tokens | 0.002380 USD/1,000 tokens  |
| GLM    | z-ai/glm-5.3-flash          | 0.000104 USD/1,000 tokens | 0.000362 USD/1,000 tokens  |

These models have a fixed price per call instead:

| Model  | sub-type                    | Price per call |
|--------|-----------------------------|----------------|
| Claude | anthropic/claude-haiku-5.5  | 0.002625 USD   |
| Claude | anthropic/claude-sonnet-5.5 | 0.022500 USD   |
| GPT    | openai/gpt-6.1-sol          | 0.022500 USD   |
| Qwen   | qwen/qwen3.8-flash          | 0.002709 USD   |
`
}

func (p *AnubisRouterProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	priceTable := map[string][2]float64{
		"google/gemini-3.8-flash":  {0.000225, 0.001125},
		"google/gemini-4-hydrogen": {0.000480, 0.002380},
		"z-ai/glm-5.3-flash":       {0.000104, 0.000362},
	}
	callPriceTable := map[string]float64{
		"anthropic/claude-haiku-5.5":  0.002625,
		"anthropic/claude-sonnet-5.5": 0.022500,
		"openai/gpt-6.1-sol":          0.022500,
		"qwen/qwen3.8-flash":          0.002709,
	}

	price := 0.0
	if priceItem, ok := priceTable[p.subType]; ok {
		inputPrice := getPrice(modelResult.PromptTokenCount, priceItem[0])
		outputPrice := getPrice(modelResult.ResponseTokenCount, priceItem[1])
		price = AddPrices(inputPrice, outputPrice)
	} else if callPrice, ok := callPriceTable[p.subType]; ok {
		price = callPrice
	}

	modelResult.TotalPrice = price
	modelResult.Currency = "USD"
	return nil
}

// getSamplingParameters returns the temperature and topP to send. A zero is left out of the request.
// Newer Claude models refuse both settings, so Claude models get neither.
func (p *AnubisRouterProvider) getSamplingParameters() (float32, float32) {
	if strings.HasPrefix(p.subType, "anthropic/") {
		return 0, 0
	}
	return p.temperature, p.topP
}

func (p *AnubisRouterProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	temperature, topP := p.getSamplingParameters()
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, temperature, topP, 0, 0, anubisRouterBaseURL, p.subType, 0, 0, "USD")
	if err != nil {
		return nil, err
	}

	modelResult, err := localProvider.QueryText(question, writer, history, prompt, knowledgeMessages, toolSession, lang)
	if err != nil {
		return nil, err
	}

	err = p.calculatePrice(modelResult, lang)
	if err != nil {
		return nil, err
	}
	return modelResult, nil
}

func (p *AnubisRouterProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("Anubis Router", p.apiKey, anubisRouterBaseURL)
}
