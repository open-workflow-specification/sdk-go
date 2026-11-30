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
	"testing"

	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRunner_TaskExportValidation(t *testing.T) {
	const source = `
document:
  dsl: '1.1.0'
  namespace: tests
  name: export-validation
  version: '1.0.0'
do:
  - produce:
      set:
        value: '${ .value }'
      export:
        schema:
          document:
            type: object
            properties:
              value:
                type: string
            required: [value]
  - afterExport:
      set:
        continued: true
      export:
        as: '${ . }'
`
	tests := []struct {
		name          string
		value         interface{}
		invalidSchema bool
		withoutSchema bool
		wantError     bool
	}{
		{name: "reject invalid exported value", value: 42, wantError: true},
		{name: "reject null exported value", value: nil, wantError: true},
		{name: "propagate malformed schema error", value: "valid", invalidSchema: true, wantError: true},
		{name: "accept valid exported value", value: "valid"},
		{name: "allow export without schema", value: 42, withoutSchema: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			workflow, err := parser.FromYAMLSource([]byte(source))
			require.NoError(t, err)
			export := (*workflow.Do)[0].GetBase().Export
			if tc.invalidSchema {
				export.Schema.Document = map[string]interface{}{"type": "not-a-json-schema-type"}
			}
			if tc.withoutSchema {
				export.Schema = nil
			}
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			originalContext := map[string]interface{}{"original": true}
			runner.GetWorkflowCtx().SetInstanceCtx(originalContext)

			output, err := runner.Run(map[string]interface{}{"value": tc.value})
			if tc.wantError {
				require.Error(t, err)
				assert.True(t, model.IsErrValidation(err))
				assert.ErrorContains(t, err, "produce")
				assert.Nil(t, output)
				assert.Equal(t, originalContext, runner.GetWorkflowCtx().GetInstanceCtx(), "invalid export must preserve the previous context and prevent the next task's export")
				return
			}

			require.NoError(t, err)
			want := map[string]interface{}{"continued": true}
			assert.Equal(t, want, output)
			assert.Equal(t, want, runner.GetWorkflowCtx().GetInstanceCtx())
		})
	}
}
