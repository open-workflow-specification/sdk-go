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
	"strings"
	"sync"
	"testing"

	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/open-workflow-specification/sdk-go/v4/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func executionWorkflow(t *testing.T, body string) *model.Workflow {
	t.Helper()
	workflow, err := parser.FromYAMLSource([]byte("document:\n  dsl: '1.0.0'\n  namespace: tests\n  name: execution-audit\n  version: '1.0.0'\n" + body))
	require.NoError(t, err)
	return workflow
}

func TestRaiseTaskRunner_OptionalErrorFields(t *testing.T) {
	workflow := executionWorkflow(t, "do:\n  - fail:\n      raise:\n        error:\n          type: https://example.com/problem\n          status: 422\n")
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	var runErr error
	require.NotPanics(t, func() { _, runErr = runner.Run(nil) })
	require.Error(t, runErr)
	raised := model.AsError(runErr)
	require.NotNil(t, raised)
	assert.Equal(t, 422, raised.Status)
	assert.Nil(t, raised.Title)
	assert.Nil(t, raised.Detail)
}

func TestRaiseTaskRunner_PreservesErrorDefinition(t *testing.T) {
	for _, standard := range []bool{false, true} {
		for _, referenced := range []bool{false, true} {
			t.Run(fmt.Sprintf("standard=%t/referenced=%t", standard, referenced), func(t *testing.T) {
				errorType := "https://example.com/problem"
				if standard {
					errorType = model.ErrorTypeValidation
				}
				definition := fmt.Sprintf("          type: %s\n          status: 422\n          title: '${ .label }'\n          detail: '${ .detail }'\n", errorType)
				body := "do:\n  - fail:\n      raise:\n        error:\n" + definition
				if referenced {
					body = "use:\n  errors:\n    problem:\n" + strings.ReplaceAll(definition, "          ", "      ") + "do:\n  - fail:\n      raise:\n        error: problem\n"
				}
				workflow := executionWorkflow(t, body)
				before, err := json.Marshal(workflow)
				require.NoError(t, err)
				for _, label := range []string{"first", "second"} {
					runner, err := NewDefaultRunner(workflow)
					require.NoError(t, err)
					_, err = runner.Run(map[string]interface{}{"label": label, "detail": "details-" + label})
					require.Error(t, err)
					raised := model.AsError(err)
					require.NotNil(t, raised)
					assert.Equal(t, errorType, raised.Type.String())
					assert.Equal(t, 422, raised.Status)
					require.NotNil(t, raised.Title)
					require.NotNil(t, raised.Detail)
					assert.Equal(t, label, raised.Title.String())
					assert.Equal(t, "details-"+label, raised.Detail.String())
				}
				after, err := json.Marshal(workflow)
				require.NoError(t, err)
				assert.JSONEq(t, string(before), string(after))
			})
		}
	}
}

func TestRaiseTaskRunner_ConcurrentErrorDefinition(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - fail:
      raise:
        error:
          type: https://example.com/problem
          status: 409
          title: '${ .label }'
          detail: '${ .label }'
`)
	runners := make([]WorkflowRunner, 8)
	for i := range runners {
		var err error
		runners[i], err = NewDefaultRunner(workflow)
		require.NoError(t, err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, runner := range runners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			label := fmt.Sprintf("run-%d", i)
			_, err := runner.Run(map[string]interface{}{"label": label})
			if assert.Error(t, err) {
				raised := model.AsError(err)
				if assert.NotNil(t, raised) {
					assert.Equal(t, label, raised.Title.String())
					assert.Equal(t, label, raised.Detail.String())
				}
			}
		}()
	}
	close(start)
	wg.Wait()
}
