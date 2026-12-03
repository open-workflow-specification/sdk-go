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

	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRunner_ConditionEvaluation(t *testing.T) {
	const header = `document:
  dsl: '1.0.0'
  namespace: tests
  name: condition-errors
  version: '1.0.0'
do:
`
	const after = `  - after:
      set:
        continued: true
        selected: '${ .selected // false }'
        iterations: '${ (.seen // []) | length }'
      export:
        as: '${ . }'
`
	fixtures := []struct {
		name string
		task string
		body string
	}{
		{"if", "guarded", `  - guarded:
      if: '%s'
      set:
        selected: true
`},
		{"switch", "choose", `  - choose:
      switch:
        - selected:
            when: '%s'
            then: matched
        - fallback:
            then: after
  - matched:
      set:
        selected: true
`},
		{"while", "repeat", `  - repeat:
      for:
        each: element
        in: [1, 2, 3]
      while: '%s'
      do:
        - visit:
            set:
              amount: '${ .amount }'
              seen: '${ (.seen // []) + [$element] }'
`},
	}
	conditions := []struct {
		name       string
		expression string
		message    string
	}{
		{"compile error", "${ $missing }", "failed to compile jq expression"},
		{"runtime error", `${ error("condition failed") }`, "condition failed"},
		{"invalid input type", "${ .amount[0] == 1 }", "jq evaluation error"},
		{"no result", "${ empty }", "no result from jq evaluation"},
		{"true", "${ true }", ""},
		{"false", "${ false }", ""},
	}
	for _, fixture := range fixtures {
		for _, condition := range conditions {
			t.Run(fixture.name+"/"+condition.name, func(t *testing.T) {
				source := header + fmt.Sprintf(fixture.body, condition.expression) + after
				workflow, err := parser.FromYAMLSource([]byte(source))
				require.NoError(t, err)
				runner, err := NewDefaultRunner(workflow)
				require.NoError(t, err)
				initialContext := map[string]interface{}{"untouched": true}
				runner.GetWorkflowCtx().SetInstanceCtx(initialContext)
				output, err := runner.Run(map[string]interface{}{"amount": 42})
				if condition.message != "" {
					require.ErrorContains(t, err, condition.message)
					require.True(t, model.IsErrExpression(err), "got %v", err)
					assert.Equal(t, fixture.task, model.AsError(err).Instance.Value)
					assert.Nil(t, output)
					assert.Equal(t, initialContext, runner.GetWorkflowCtx().GetInstanceCtx(), "the following task must not run and replace workflow context")
					vars := runner.GetWorkflowCtx().GetVars()
					assert.NotContains(t, vars, "$element", "loop variables must be removed after a failing condition")
					return
				}

				require.NoError(t, err)
				iterations := 0
				if fixture.name == "while" {
					iterations = 1
					if condition.name == "true" {
						iterations = 3
					}
				}
				want := map[string]interface{}{
					"continued":  true,
					"selected":   fixture.name != "while" && condition.name == "true",
					"iterations": iterations,
				}
				assert.Equal(t, want, output)
				assert.Equal(t, want, runner.GetWorkflowCtx().GetInstanceCtx())
			})
		}
	}
}
