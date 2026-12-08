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

const inferenceNetBaseURL = "https://api.inference.net/v1"

type InferenceNetProvider struct {
	subType     string
	apiKey      string
	temperature float32
	topP        float32
}

func NewInferenceNetProvider(subType string, apiKey string, temperature float32, topP float32) (*InferenceNetProvider, error) {
	return &InferenceNetProvider{
		subType:     subType,
		apiKey:      apiKey,
		temperature: temperature,
		topP:        topP,
	}, nil
}

func (p *InferenceNetProvider) GetPricing() string {
	return `URL:
https://inference.net/models

| Model       | sub-type                          | Input Price per 1K tokens | Output Price per 1K tokens |
|-------------|-----------------------------------|---------------------------|----------------------------|
| Kimi        | kimi-k3.1-pro-cyber               | 0.002000 USD/1,000 tokens | 0.010000 USD/1,000 tokens  |
| Kimi        | moonshotai/kimi-k3.1-pro          | 0.001800 USD/1,000 tokens | 0.009000 USD/1,000 tokens  |
| DeepSeek    | deepseek-v4.1-flash-1017-cyber    | 0.000300 USD/1,000 tokens | 0.001000 USD/1,000 tokens  |
| DeepSeek    | deepseek-v4.1-flash-1017          | 0.000080 USD/1,000 tokens | 0.000635 USD/1,000 tokens  |
| DeepSeek    | deepseek-v4.1-flash               | 0.000103 USD/1,000 tokens | 0.000600 USD/1,000 tokens  |
| GLM         | glm-5.3                           | 0.000320 USD/1,000 tokens | 0.003000 USD/1,000 tokens  |
| GLM         | glm-5.3-flash                     | 0.000100 USD/1,000 tokens | 0.000350 USD/1,000 tokens  |
| Schematron  | inference-net/schematron-v2-turbo | 0.000030 USD/1,000 tokens | 0.000150 USD/1,000 tokens  |
`
}

func (p *InferenceNetProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	priceTable := map[string][2]float64{
		"kimi-k3.1-pro-cyber":               {0.002000, 0.010000},
		"moonshotai/kimi-k3.1-pro":          {0.001800, 0.009000},
		"deepseek-v4.1-flash-1017-cyber":    {0.000300, 0.001000},
		"deepseek-v4.1-flash-1017":          {0.000080, 0.000635},
		"deepseek-v4.1-flash":               {0.000103, 0.000600},
		"glm-5.3":                           {0.000320, 0.003000},
		"glm-5.3-flash":                     {0.000100, 0.000350},
		"inference-net/schematron-v2-turbo": {0.000030, 0.000150},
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

func (p *InferenceNetProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, p.temperature, p.topP, 0, 0, inferenceNetBaseURL, p.subType, 0, 0, "USD")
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

func (p *InferenceNetProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("inference.net", p.apiKey, inferenceNetBaseURL)
}
