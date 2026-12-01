// Copyright 2026 The Open Workflow Specification Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package impl

import (
	"fmt"
	"testing"

	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRunner_ExplicitContinue(t *testing.T) {
	for _, tc := range []struct {
		name       string
		firstThen  string
		secondThen string
		thirdThen  string
		want       float64
	}{
		{name: "implicit", want: 3},
		{name: "first", firstThen: "continue", want: 3},
		{name: "middle", secondThen: "continue", want: 3},
		{name: "last", thirdThen: "continue", want: 3},
		{name: "all", firstThen: "continue", secondThen: "continue", thirdThen: "continue", want: 3},
		{name: "named target", firstThen: "third", want: 2},
		{name: "termination", firstThen: "end", want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			then := func(value string) string {
				if value == "" {
					return ""
				}
				return "      then: " + value + "\n"
			}
			source := fmt.Sprintf(`document:
  dsl: '1.0.0'
  namespace: examples
  name: explicit-continue
  version: '1.0.0'
do:
  - first:
      set:
        value: 1
%s  - second:
      set:
        value: '${ .value + 1 }'
%s  - third:
      set:
        value: '${ .value + 1 }'
%s`, then(tc.firstThen), then(tc.secondThen), then(tc.thirdThen))
			workflow, err := parser.FromYAMLSource([]byte(source))
			require.NoError(t, err)
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			output, err := runner.Run(map[string]interface{}{})
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": tc.want}, output)
		})
	}
}

func TestWorkflowRunner_SwitchContinue(t *testing.T) {
	for _, tc := range []struct {
		name      string
		matched   bool
		outerThen string
	}{
		{name: "matched case", matched: true},
		{name: "default case"},
		{name: "case overrides outer directive", matched: true, outerThen: "      then: bypass\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := fmt.Sprintf(`document:
  dsl: '1.0.0'
  namespace: examples
  name: switch-continue
  version: '1.0.0'
do:
  - choose:
%s      switch:
        - selected:
            when: '${ .matched }'
            then: continue
        - fallback:
            then: continue
  - after:
      set:
        value: 2
      then: end
  - bypass:
      set:
        value: 99
`, tc.outerThen)
			workflow, err := parser.FromYAMLSource([]byte(source))
			require.NoError(t, err)
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			output, err := runner.Run(map[string]interface{}{"matched": tc.matched})
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": float64(2)}, output)
		})
	}

	t.Run("last task", func(t *testing.T) {
		workflow, err := parser.FromYAMLSource([]byte(`document:
  dsl: '1.0.0'
  namespace: examples
  name: switch-continue-last
  version: '1.0.0'
do:
  - first:
      set:
        value: 1
  - choose:
      switch:
        - fallback:
            then: continue
`))
		require.NoError(t, err)
		runner, err := NewDefaultRunner(workflow)
		require.NoError(t, err)
		output, err := runner.Run(map[string]interface{}{})
		require.NoError(t, err)
		assert.Equal(t, map[string]interface{}{"value": float64(1)}, output)
	})
}
