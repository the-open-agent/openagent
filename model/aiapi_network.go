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

const aiapiNetworkBaseURL = "https://api.aiapi.network/v1"

type AIAPINetworkProvider struct {
	subType     string
	apiKey      string
	temperature float32
	topP        float32
}

func NewAIAPINetworkProvider(subType string, apiKey string, temperature float32, topP float32) (*AIAPINetworkProvider, error) {
	return &AIAPINetworkProvider{
		subType:     subType,
		apiKey:      apiKey,
		temperature: temperature,
		topP:        topP,
	}, nil
}

func (p *AIAPINetworkProvider) GetPricing() string {
	return `URL:
https://aiapi.network/pricing.md

| Model    | sub-type            | Input Price per 1K tokens  | Output Price per 1K tokens |
|----------|---------------------|----------------------------|----------------------------|
| DeepSeek | deepseek-v4.1-flash | 0.0000648 USD/1,000 tokens | 0.0002304 USD/1,000 tokens |
| GLM      | glm-5.3-flash       | 0.0000390 USD/1,000 tokens | 0.0001300 USD/1,000 tokens |
| GPT      | gpt-6.1-terra       | 0.0007500 USD/1,000 tokens | 0.0037500 USD/1,000 tokens |
`
}

func (p *AIAPINetworkProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	priceTable := map[string][2]float64{
		"deepseek-v4.1-flash": {0.0000648, 0.0002304},
		"glm-5.3-flash":       {0.0000390, 0.0001300},
		"gpt-6.1-terra":       {0.0007500, 0.0037500},
	}

	price := 0.0
	if priceItem, ok := priceTable[p.subType]; ok {
		inputPrice := getPrice(modelResult.PromptTokenCount, priceItem[0])
		outputPrice := getPrice(modelResult.ResponseTokenCount, priceItem[1])
		price = AddPrices(inputPrice, outputPrice)
	}

	modelResult.TotalPrice = price
	modelResult.Currency = "USD"
	return nil
}

func (p *AIAPINetworkProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, p.temperature, p.topP, 0, 0, aiapiNetworkBaseURL, p.subType, 0, 0, "USD")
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

func (p *AIAPINetworkProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("aiapi.network", p.apiKey, aiapiNetworkBaseURL)
}
