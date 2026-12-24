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

const aigrowBaseURL = "https://aigrow.gg/v1"

type AigrowProvider struct {
	subType     string
	apiKey      string
	temperature float32
	topP        float32
}

func NewAigrowProvider(subType string, apiKey string, temperature float32, topP float32) (*AigrowProvider, error) {
	return &AigrowProvider{
		subType:     subType,
		apiKey:      apiKey,
		temperature: temperature,
		topP:        topP,
	}, nil
}

func (p *AigrowProvider) GetPricing() string {
	return `URL:
https://aigrow.gg/ai-api

| Model  | sub-type          | Input Price per 1K tokens | Output Price per 1K tokens |
|--------|-------------------|---------------------------|----------------------------|
| Claude | claude-haiku-5.5  | 0.000040 USD/1,000 tokens | 0.000200 USD/1,000 tokens  |
| Claude | claude-sonnet-5.6 | 0.001000 USD/1,000 tokens | 0.005000 USD/1,000 tokens  |
| Claude | claude-sonnet-5.5 | 0.000800 USD/1,000 tokens | 0.004000 USD/1,000 tokens  |
| Claude | claude-opus-5.6   | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| GPT    | gpt-6.1-sol       | 0.000500 USD/1,000 tokens | 0.002500 USD/1,000 tokens  |
| GPT    | gpt-6.2-astra     | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| GPT    | gpt-6.3-astra     | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| Gemini | gemini-4-argon    | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| Kimi   | kimi-k3.1-pro     | 0.001000 USD/1,000 tokens | 0.005000 USD/1,000 tokens  |
`
}

func (p *AigrowProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	priceTable := map[string][2]float64{
		"claude-haiku-5.5":  {0.000040, 0.000200},
		"claude-sonnet-5.6": {0.001000, 0.005000},
		"claude-sonnet-5.5": {0.000800, 0.004000},
		"claude-opus-5.6":   {0.002000, 0.010000},
		"gpt-6.1-sol":       {0.000500, 0.002500},
		"gpt-6.2-astra":     {0.002000, 0.010000},
		"gpt-6.3-astra":     {0.002000, 0.010000},
		"gemini-4-argon":    {0.002000, 0.010000},
		"kimi-k3.1-pro":     {0.001000, 0.005000},
	}

	price := 0.0
	if priceItem, ok := priceTable[p.subType]; ok {
		// Claude Haiku 5.5 has a higher rate for prompts above 100K tokens
		if p.subType == "claude-haiku-5.5" && modelResult.PromptTokenCount > 100000 {
			priceItem = [2]float64{0.000200, 0.001000}
		}
		inputPrice := getPrice(modelResult.PromptTokenCount, priceItem[0])
		outputPrice := getPrice(modelResult.ResponseTokenCount, priceItem[1])
		price = AddPrices(inputPrice, outputPrice)
	}

	modelResult.TotalPrice = price
	modelResult.Currency = "USD"
	return nil
}

// getSamplingParameters returns the temperature and topP to send. A zero is left out of the request.
// Claude models are meant to get a temperature or top_p, not both, so they only get the temperature.
// Claude Opus 5.6 and Claude Sonnet 5.6 refuse both settings, except a temperature of 1.
func (p *AigrowProvider) getSamplingParameters() (float32, float32) {
	if p.subType == "claude-opus-5.6" || p.subType == "claude-sonnet-5.6" {
		return 0, 0
	}
	if strings.HasPrefix(p.subType, "claude-") {
		return p.temperature, 0
	}
	return p.temperature, p.topP
}

func (p *AigrowProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	temperature, topP := p.getSamplingParameters()
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, temperature, topP, 0, 0, aigrowBaseURL, p.subType, 0, 0, "USD")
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

func (p *AigrowProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("AIGROW", p.apiKey, aigrowBaseURL)
}
