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
	"sync"
	"testing"

	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForTaskRunner_ConcurrentWorkflowDefinition(t *testing.T) {
	workflow, err := parser.FromYAMLSource([]byte(`document:
  dsl: '1.0.0'
  namespace: tests
  name: shared-loop
  version: '1.0.0'
do:
  - collect:
      for:
        each: item
        at: index
        in: ${ [1, 2, 3] }
      do:
        - record:
            set:
              result: ${ $item }
`))
	require.NoError(t, err)
	before, err := json.Marshal(workflow)
	require.NoError(t, err)
	runners := make([]WorkflowRunner, 8)
	for i := range runners {
		runners[i], err = NewDefaultRunner(workflow)
		require.NoError(t, err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, runner := range runners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			output, runErr := runner.Run(nil)
			assert.NoError(t, runErr)
			assert.Equal(t, map[string]interface{}{"result": 3}, output)
		}()
	}
	close(start)
	wg.Wait()
	after, err := json.Marshal(workflow)
	require.NoError(t, err)
	assert.JSONEq(t, string(before), string(after))
}

func TestForTaskRunner_PreservesLoopDefinition(t *testing.T) {
	for _, tt := range []struct {
		name, config, each, at string
	}{
		{name: "defaults", each: "$item", at: "$index"},
		{name: "named", config: "        each: fruit\n        at: offset\n", each: "$fruit", at: "$offset"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			workflow, err := parser.FromYAMLSource([]byte(fmt.Sprintf(`document:
  dsl: '1.0.0'
  namespace: tests
  name: reusable-loop
  version: '1.0.0'
do:
  - collect:
      for:
%s        in: ${ [1, 2, 3] }
      do:
        - record:
            set:
              result: ${ %s }
              index: ${ %s }
`, tt.config, tt.each, tt.at)))
			require.NoError(t, err)
			before, err := json.Marshal(workflow)
			require.NoError(t, err)
			for i := 0; i < 2; i++ {
				runner, err := NewDefaultRunner(workflow)
				require.NoError(t, err)
				output, err := runner.Run(nil)
				require.NoError(t, err)
				assert.Equal(t, map[string]interface{}{"result": 3, "index": 2}, output)
				vars := runner.GetWorkflowCtx().GetVars()
				assert.NotContains(t, vars, tt.each)
				assert.NotContains(t, vars, tt.at)
			}
			after, err := json.Marshal(workflow)
			require.NoError(t, err)
			assert.JSONEq(t, string(before), string(after))
		})
	}
}
