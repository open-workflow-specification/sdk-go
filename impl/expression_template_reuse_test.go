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
	"encoding/json"
	"fmt"
	"testing"

	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRunner_ReusesExpressionTemplates(t *testing.T) {
	for _, tt := range []struct {
		name           string
		workflowConfig string
		taskConfig     string
	}{
		{
			name: "workflow input",
			workflowConfig: `input:
  from:
    value: ${ .value }`,
		},
		{
			name: "workflow output",
			workflowConfig: `output:
  as:
    value: ${ .value }`,
		},
		{
			name: "task input",
			taskConfig: `      input:
        from:
          value: ${ .value }`,
		},
		{
			name: "task output",
			taskConfig: `      output:
        as:
          value: ${ .value }`,
		},
		{
			name: "task export",
			workflowConfig: `output:
  as: ${ $context }`,
			taskConfig: `      export:
        as:
          value: ${ .value }`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := fmt.Sprintf(`document:
  dsl: '1.0.0'
  namespace: tests
  name: reusable-expressions
  version: '1.0.0'
%s
do:
  - echo:
      set:
        value: ${ .value }
%s
`, tt.workflowConfig, tt.taskConfig)
			workflow, err := parser.FromYAMLSource([]byte(source))
			require.NoError(t, err)
			definition, err := json.Marshal(workflow)
			require.NoError(t, err)

			for _, value := range []string{"first", "second"} {
				runner, err := NewDefaultRunner(workflow)
				require.NoError(t, err)
				output, err := runner.Run(map[string]interface{}{"value": value})
				require.NoError(t, err)
				assert.Equal(t, map[string]interface{}{"value": value}, output)
			}

			after, err := json.Marshal(workflow)
			require.NoError(t, err)
			assert.JSONEq(t, string(definition), string(after), "execution must preserve the workflow definition")
		})
	}
}

func TestForTaskRunner_ReevaluatesOutputTemplate(t *testing.T) {
	workflow, err := parser.FromYAMLSource([]byte(`document:
  dsl: '1.0.0'
  namespace: tests
  name: loop-output-expressions
  version: '1.0.0'
do:
  - collect:
      for:
        each: item
        in: ${ [1, 2, 3] }
      do:
        - record:
            set:
              values: ${ .values }
              value: ${ $item }
            output:
              as:
                values: ${ .values + [.value] }
`))
	require.NoError(t, err)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"values": []interface{}{1, 2, 3}}, output)
}
