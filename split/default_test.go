// Copyright 2026 The OpenAgent Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !skipCi
// +build !skipCi

package split

import (
	"reflect"
	"testing"
)

func TestDefaultSplitCodeBlocks(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "fence with a language",
			text: "Intro\n```python\na = 1\n```\nText after the code.",
			want: []string{"Intro\na = 1\n\nText after the code."},
		},
		{
			name: "long block with a language is a section of its own",
			text: "Intro\n```go\na\nb\nc\nd\ne\n```\nText after the code.",
			want: []string{"Intro", "a\nb\nc\nd\ne\n", "Text after the code."},
		},
		{
			name: "fence that is never closed",
			text: "Intro\n```\na = 1\nb = 2",
			want: []string{"Intro", "a = 1\nb = 2\n"},
		},
		{
			name: "code on one line is not a fence",
			text: "Intro\n```a = 1```\nText after the code.",
			want: []string{"Intro\n```a = 1```\nText after the code."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewDefaultSplitProvider("")
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.SplitText(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
