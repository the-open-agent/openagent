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
	"net/http"

	"github.com/sashabaranov/go-openai"
	"github.com/the-open-agent/openagent/proxy"
)

const trustedRouterBaseURL = "https://api.trustedrouter.com/v1"

type TrustedRouterProvider struct {
	subType     string
	apiKey      string
	baseURL     string
	temperature float32
	topP        float32
}

func NewTrustedRouterProvider(subType string, apiKey string, temperature float32, topP float32) (*TrustedRouterProvider, error) {
	return &TrustedRouterProvider{
		subType:     subType,
		apiKey:      apiKey,
		baseURL:     trustedRouterBaseURL,
		temperature: temperature,
		topP:        topP,
	}, nil
}

// trustedRouterTransport sends the same app name and URL as the OpenRouter provider.
type trustedRouterTransport struct {
	base http.RoundTripper
}

func (t *trustedRouterTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("HTTP-Referer", "https://openagentai.org")
	req.Header.Set("X-Title", "OpenAgent")
	return t.base.RoundTrip(req)
}

func (p *TrustedRouterProvider) getClient() *openai.Client {
	config := openai.DefaultConfig(p.apiKey)
	config.BaseURL = p.baseURL

	base := http.DefaultTransport
	if proxy.ProxyHttpClient != nil && proxy.ProxyHttpClient.Transport != nil {
		base = proxy.ProxyHttpClient.Transport
	}
	config.HTTPClient = &http.Client{Transport: &trustedRouterTransport{base: base}}

	return openai.NewClientWithConfig(config)
}

func (p *TrustedRouterProvider) GetPricing() string {
	return `URL:
https://trustedrouter.com/models?utm_source=openagent

| Model Name                        | Prompt cost ($ per 1k tokens) | Completion cost ($ per 1k tokens) | Context (tokens) |
|-----------------------------------|-------------------------------|-----------------------------------|------------------|
| anthropic/claude-fable-5.2        | $0.00844                      | $0.0422                           | 1,000,000        |
| anthropic/claude-opus-5.6         | $0.00422                      | $0.0211                           | 1,000,000        |
| anthropic/claude-sonnet-5.6       | $0.00211                      | $0.01055                          | 1,000,000        |
| anthropic/claude-haiku-5.5        | $0.0001055                    | $0.0005275                        | 1,000,000        |
| openai/gpt-6.3-astra              | $0.00844                      | $0.0422                           | 1,050,000        |
| openai/gpt-6.2-sol                | $0.00211                      | $0.01055                          | 1,050,000        |
| openai/gpt-6.1-terra              | $0.001055                     | $0.005275                         | 1,050,000        |
| openai/gpt-6-luna                 | $0.0001055                    | $0.0005275                        | 1,050,000        |
| openai/gpt-5.3-codex              | $0.00184625                   | $0.01477                          | 400,000          |
| google/gemini-3.1-pro-preview     | $0.00211                      | $0.01266                          | 1,048,576        |
| google/gemini-3.8-flash           | $0.00079125                   | $0.00395625                       | 1,048,576        |
| google/gemini-3.1-flash-lite      | $0.00026375                   | $0.0015825                        | 1,048,576        |
| deepseek/deepseek-v4-pro          | $0.00015825                   | $0.000633                         | 1,048,576        |
| deepseek/deepseek-v4.1-flash      | $0.00001055                   | $0.0002532                        | 1,048,576        |
| deepseek/deepseek-v4-flash        | $0.00009495                   | $0.0001899                        | 1,048,576        |
| x-ai/grok-4.7                     | $0.00211                      | $0.00633                          | 500,000          |
| x-ai/grok-4.3                     | $0.00131875                   | $0.0026375                        | 1,000,000        |
| qwen/qwen3.8-max                  | $0.001477                     | $0.004431                         | 1,000,000        |
| qwen/qwen3.8-flash                | $0.00011922                   | $0.00040301                       | 1,000,000        |
| moonshotai/kimi-k3.1-pro          | $0.0002532                    | $0.0041567                        | 1,048,576        |
| moonshotai/kimi-k3                | $0.00020045                   | $0.00870375                       | 1,048,576        |
| z-ai/glm-5.4                      | $0.0007385                    | $0.002321                         | 1,048,576        |
| z-ai/glm-5.3                      | $0.0001899                    | $0.001477                         | 1,048,576        |
| minimax/minimax-m4                | $0.000844                     | $0.0032705                        | 1,048,576        |
| minimax/minimax-m3.1-flash        | $0.00015825                   | $0.000633                         | 1,048,576        |
| mistralai/mistral-large-4         | $0.0007385                    | $0.0022155                        | 1,048,576        |
| mistralai/mistral-5-flash         | $0.00022155                   | $0.000633                         | 1,048,576        |
| meta-llama/llama-4-maverick       | $0.0005275                    | $0.0015825                        | 524,288          |
| meta-llama/llama-3.3-70b-instruct | $0.000211                     | $0.0005275                        | 131,072          |
`
}

func (p *TrustedRouterProvider) calculatePrice(modelResult *ModelResult, lang string) error {
	// A model that is not in the table below reports price = 0 rather than failing the request.
	priceTable := map[string][2]float64{
		"anthropic/claude-fable-5.2":        {0.00844, 0.0422},
		"anthropic/claude-opus-5.6":         {0.00422, 0.0211},
		"anthropic/claude-sonnet-5.6":       {0.00211, 0.01055},
		"anthropic/claude-haiku-5.5":        {0.0001055, 0.0005275},
		"openai/gpt-6.3-astra":              {0.00844, 0.0422},
		"openai/gpt-6.2-sol":                {0.00211, 0.01055},
		"openai/gpt-6.1-terra":              {0.001055, 0.005275},
		"openai/gpt-6-luna":                 {0.0001055, 0.0005275},
		"openai/gpt-5.3-codex":              {0.00184625, 0.01477},
		"google/gemini-3.1-pro-preview":     {0.00211, 0.01266},
		"google/gemini-3.8-flash":           {0.00079125, 0.00395625},
		"google/gemini-3.1-flash-lite":      {0.00026375, 0.0015825},
		"deepseek/deepseek-v4-pro":          {0.00015825, 0.000633},
		"deepseek/deepseek-v4.1-flash":      {0.00001055, 0.0002532},
		"deepseek/deepseek-v4-flash":        {0.00009495, 0.0001899},
		"x-ai/grok-4.7":                     {0.00211, 0.00633},
		"x-ai/grok-4.3":                     {0.00131875, 0.0026375},
		"qwen/qwen3.8-max":                  {0.001477, 0.004431},
		"qwen/qwen3.8-flash":                {0.00011922, 0.00040301},
		"moonshotai/kimi-k3.1-pro":          {0.0002532, 0.0041567},
		"moonshotai/kimi-k3":                {0.00020045, 0.00870375},
		"z-ai/glm-5.4":                      {0.0007385, 0.002321},
		"z-ai/glm-5.3":                      {0.0001899, 0.001477},
		"minimax/minimax-m4":                {0.000844, 0.0032705},
		"minimax/minimax-m3.1-flash":        {0.00015825, 0.000633},
		"mistralai/mistral-large-4":         {0.0007385, 0.0022155},
		"mistralai/mistral-5-flash":         {0.00022155, 0.000633},
		"meta-llama/llama-4-maverick":       {0.0005275, 0.0015825},
		"meta-llama/llama-3.3-70b-instruct": {0.000211, 0.0005275},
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

func (p *TrustedRouterProvider) QueryText(question string, writer io.Writer, history []*RawMessage, prompt string, knowledgeMessages []*RawMessage, toolSession *ToolSession, lang string) (*ModelResult, error) {
	localProvider, err := NewLocalModelProvider("Custom-think", "custom-model", p.apiKey, p.temperature, p.topP, 0, 0, p.baseURL, p.subType, 0, 0, "USD")
	if err != nil {
		return nil, err
	}
	localProvider.customClient = p.getClient()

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

func (p *TrustedRouterProvider) ListModels() ([]string, error) {
	return openaiCompatibleListModels("trustedrouter", p.apiKey, p.baseURL)
}
