// Copyright 2024 The OpenAgent Authors. All Rights Reserved.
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

package split

import (
	"regexp"
	"strings"

	"github.com/the-open-agent/openagent/model"
)

type DefaultSplitProvider struct {
	TextType string
}

func NewDefaultSplitProvider(textType string) (*DefaultSplitProvider, error) {
	typ := "default"
	if textType != "" {
		typ = textType
	}
	return &DefaultSplitProvider{
		TextType: typ,
	}, nil
}

func (p *DefaultSplitProvider) SplitText(text string) ([]string, error) {
	const maxLength = 210
	sections := []string{}
	var currentSection strings.Builder
	var codeBlock strings.Builder
	inCodeBlock := false
	codeBlockLines := 0

	lines := strings.Split(text, "\n")
	emptyLineCount := 0

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if line == "" {
			emptyLineCount++
			if emptyLineCount >= 4 && currentSection.Len() > 0 {
				sections = append(sections, currentSection.String())
				currentSection.Reset()
			}
			continue
		} else {
			emptyLineCount = 0
		}

		if line == "```" || (!inCodeBlock && isCodeFenceStart(line)) {
			if inCodeBlock {
				inCodeBlock = false
				if codeBlockLines >= 5 {
					if currentSection.Len() > 0 {
						sections = append(sections, currentSection.String())
						currentSection.Reset()
					}
					sections = append(sections, codeBlock.String())
				} else if codeBlock.Len() > 0 {
					if currentSection.Len() > 0 {
						currentSection.WriteString("\n")
					}
					currentSection.WriteString(codeBlock.String())
				}
				codeBlock.Reset()
				codeBlockLines = 0
			} else {
				inCodeBlock = true
			}
			continue
		}

		if inCodeBlock {
			codeBlock.WriteString(line + "\n")
			codeBlockLines++
			if codeBlockLines >= 20 {
				if currentSection.Len() > 0 {
					sections = append(sections, currentSection.String())
					currentSection.Reset()
				}
				sections = append(sections, codeBlock.String())
				codeBlock.Reset()
				codeBlockLines = 0
			}
			continue
		}

		if p.isSeparator(line) {
			if currentSection.Len() > 0 {
				sections = append(sections, currentSection.String())
				currentSection.Reset()
			}
			currentSection.WriteString(line + "\n")
			continue
		}

		tokenSize, err := model.GetTokenSize("gpt-3.5-turbo", currentSection.String()+line)
		if err != nil {
			return nil, err
		}

		if tokenSize <= maxLength {
			if currentSection.Len() > 0 {
				currentSection.WriteString("\n")
			}
			currentSection.WriteString(line)
		} else {
			if currentSection.Len() > 0 {
				sections = append(sections, currentSection.String())
				currentSection.Reset()
			}
			// The line itself may exceed maxLength; split it by words
			lineTokenSize, err := model.GetTokenSize("gpt-3.5-turbo", line)
			if err != nil {
				return nil, err
			}
			if lineTokenSize <= maxLength {
				currentSection.WriteString(line)
			} else {
				parts, err := splitLongLine(line, maxLength)
				if err != nil {
					return nil, err
				}
				if len(parts) > 0 {
					sections = append(sections, parts[:len(parts)-1]...)
					currentSection.WriteString(parts[len(parts)-1])
				}
			}
		}
	}

	if currentSection.Len() > 0 {
		sections = append(sections, currentSection.String())
	}

	// The text ended inside a code block; keep what was collected
	if codeBlock.Len() > 0 {
		sections = append(sections, codeBlock.String())
	}

	return sections, nil
}

// isCodeFenceStart reports whether the line opens a code block, e.g. "```" or "```python"
func isCodeFenceStart(line string) bool {
	info, ok := strings.CutPrefix(line, "```")
	return ok && !strings.Contains(info, "`")
}

func isSectionSeparator(line string) bool {
	// Check for chapter or section titles
	if strings.HasPrefix(line, "Chapter") || strings.HasPrefix(line, "Section") {
		return true
	}
	// Check for numeric bullet points (e.g., "1. ", "2. ")
	matched, _ := regexp.MatchString(`^\d+\.\s`, line)
	return matched
}

func isMarkdownSeparator(line string) bool {
	// Check Markdown titles (1-6 '#' followed by spaces)
	if matched, _ := regexp.MatchString(`^#{1,6}\s+`, line); matched {
		return true
	}
	// Check the numerical sequence number (e.g. "1.", "2. "）
	if matched, _ := regexp.MatchString(`^\d+\.\s`, line); matched {
		return true
	}
	return false
}

func (p *DefaultSplitProvider) isSeparator(line string) bool {
	if p.TextType == "markdown" {
		return isMarkdownSeparator(line)
	} else {
		return isSectionSeparator(line)
	}
}
