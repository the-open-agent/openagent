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
)

const quickSilverProBaseURL = "https://api.quicksilverpro.io/v1"

type QuickSilverProProvider struct {
	subType     string
	apiKey      string
	temperature float32
	topP        float32
}

func NewQuickSilverProProvider(subType string, apiKey string, temperature float32, topP float32) (*QuickSilverProProvider, error) {
	return &QuickSilverProProvider{
		subType:     subType,
		apiKey:      apiKey,
		temperature: temperature,
		topP:        topP,
	}, nil
}

func (p *QuickSilverProProvider) GetPricing() string {
	return `URL:
https://quicksilverpro.io/pricing/

| Model    | sub-type                 | Input Price per 1K tokens | Output Price per 1K tokens |
|----------|--------------------------|---------------------------|----------------------------|
| DeepSeek | deepseek-v4.1-flash-1214 | 0.000075 USD/1,000 tokens | 0.000300 USD/1,000 tokens  |
| GLM      | glm-5.4                  | 0.001540 USD/1,000 tokens | 0.004840 USD/1,000 tokens  |
| GPT      | gpt-6.2-sol              | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| Kimi     | kimi-k3.1-pro            | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| Qwen     | qwen4-max                | 0.001500 USD/1,000 tokens | 0.004500 USD/1,000 tokens  |
| Qwen     | qwen4-35b-a3b            | 0.000066 USD/1,000 tokens | 0.000396 USD/1,000 tokens  |
`
}

func (p *QuickSilverProProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	priceTable := map[string][2]float64{
		"deepseek-v4.1-flash-1214": {0.000075, 0.000300},
		"glm-5.4":                  {0.001540, 0.004840},
		"gpt-6.2-sol":              {0.002000, 0.010000},
		"kimi-k3.1-pro":            {0.002000, 0.010000},
		"qwen4-max":                {0.001500, 0.004500},
		"qwen4-35b-a3b":            {0.000066, 0.000396},
	}

	price := 0.0
	if priceItem, ok := priceTable[p.subType]; ok {
		// GPT-6.2 Sol has a higher rate for prompts above 200K tokens
		if p.subType == "gpt-6.2-sol" && modelResult.PromptTokenCount > 200000 {
			priceItem = [2]float64{0.004000, 0.015000}
		}
		inputPrice := getPrice(modelResult.PromptTokenCount, priceItem[0])
		outputPrice := getPrice(modelResult.ResponseTokenCount, priceItem[1])
		price = AddPrices(inputPrice, outputPrice)
	}

	modelResult.TotalPrice = price
	modelResult.Currency = "USD"
	return nil
}

func (p *QuickSilverProProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, p.temperature, p.topP, 0, 0, quickSilverProBaseURL, p.subType, 0, 0, "USD")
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

func (p *QuickSilverProProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("QuickSilver Pro", p.apiKey, quickSilverProBaseURL)
}
