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
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForTaskRunner_RestoresOuterBindings(t *testing.T) {
	for _, collection := range []string{"[1, 2]", "[]"} {
		t.Run(collection, func(t *testing.T) {
			workflow := executionWorkflow(t, fmt.Sprintf(`do:
  - outer:
      for:
        in: [10, 20]
      do:
        - inner:
            for:
              in: %s
            do:
              - innerValue:
                  set:
                    value: '${ $item }'
        - outerValue:
            set:
              value: '${ $item }'
              index: '${ $index }'
`, collection))
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			output, err := runner.Run(nil)
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": float64(20), "index": 1}, output)
			vars := runner.GetWorkflowCtx().GetVars()
			assert.NotContains(t, vars, "$item")
			assert.NotContains(t, vars, "$index")
		})
	}
}

func TestForkTaskRunner_TaskPipeline(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - parallel:
      fork:
        branches:
          - branch:
              input:
                from:
                  seed: '${ .value + 1 }'
              set:
                value: '${ .seed }'
              output:
                as:
                  answer: '${ .value * 2 }'
                  name: '${ $task.name }'
                  reference: '${ $task.reference }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(map[string]interface{}{"value": 5})
	require.NoError(t, err)
	assert.Equal(t, []interface{}{map[string]interface{}{"answer": 12, "name": "branch", "reference": "/do/0/parallel/fork/branches/0/branch"}}, output)
}

func TestForkTaskRunner_OutputValidation(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - parallel:
      fork:
        branches:
          - branch:
              set:
                value: not-a-number
              output:
                schema:
                  document:
                    type: object
                    properties:
                      value:
                        type: number
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	_, err = runner.Run(nil)
	require.Error(t, err)
	assert.True(t, model.IsErrValidation(err))
}

func TestForkTaskRunner_ConditionalBranch(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - parallel:
      fork:
        branches:
          - skipped:
              if: '${ false }'
              set:
                changed: true
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	input := map[string]interface{}{"original": true}
	output, err := runner.Run(input)
	require.NoError(t, err)
	assert.Equal(t, []interface{}{input}, output)
}

func TestWorkflowRunner_SwitchTermination(t *testing.T) {
	for _, directive := range []string{"exit", "end"} {
		t.Run(directive, func(t *testing.T) {
			workflow := executionWorkflow(t, fmt.Sprintf(`do:
  - choose:
      switch:
        - selected:
            when: '${ true }'
            then: %s
  - unwanted:
      set:
        ran: true
`, directive))
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			input := map[string]interface{}{"original": true}
			output, err := runner.Run(input)
			require.NoError(t, err)
			assert.Equal(t, input, output)
		})
	}
}

func TestWorkflowRunner_SwitchDataFlow(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - choose:
      input:
        from:
          match: true
          value: '${ .value + 1 }'
      switch:
        - selected:
            when: '${ .match }'
            then: continue
      output:
        as:
          result: '${ .value * 2 }'
      export:
        as: '${ . }'
  - read:
      set:
        exported: '${ $context.result }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(map[string]interface{}{"value": 5, "match": false})
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"exported": 12}, output)
	assert.Equal(t, map[string]interface{}{"result": 12}, runner.GetWorkflowCtx().GetInstanceCtx())
}

func TestDoTaskRunner_RestoresParentMetadata(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - parent:
      do:
        - child:
            set:
              value: 1
      output:
        as:
          name: '${ $task.name }'
          reference: '${ $task.reference }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"name": "parent", "reference": "/do/0/parent"}, output)
}

func TestWorkflowRunner_ScopedTaskReferences(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - same:
      do:
        - same:
            set:
              reference: '${ $task.reference }'
  - a/b~c:
      set:
        nested: '${ .reference }'
        reference: '${ $task.reference }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"nested": "/do/0/same/do/0/same", "reference": "/do/1/a~1b~0c"}, output)
}

func TestWorkflowRunner_RejectsUnsupportedSchemaFormat(t *testing.T) {
	workflow := executionWorkflow(t, `input:
  schema:
    format: custom
    document:
      type: object
do:
  - run:
      set:
        ran: true
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	_, err = runner.Run(map[string]interface{}{})
	require.Error(t, err)
	assert.True(t, model.IsErrValidation(err))
	assert.ErrorContains(t, err, "unsupported schema format")
}

func TestGenerateJSONPointer_TaskFieldCollision(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - document:
      set:
        value: 1
`)
	for range 100 {
		pointer, err := GenerateJSONPointer(workflow, "document")
		require.NoError(t, err)
		require.Equal(t, "/do/0/document", pointer)
	}
	for _, target := range []interface{}{workflow.Document, &workflow.Document} {
		pointer, err := GenerateJSONPointer(workflow, target)
		require.NoError(t, err)
		assert.Equal(t, "/document", pointer)
	}
}

func TestForkTaskRunner_NonCompetingCancelledParent(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	fork := ForkTaskRunner{
		Task: &model.ForkTask{}, TaskName: "parallel",
		BranchRunners: []TaskRunner{forkBranchFunc(func(input interface{}, _ TaskSupport) (interface{}, error) { return input, nil })},
	}
	_, err := fork.Run(nil, newTaskSupport(withContext(parent)))
	require.Error(t, err)
	assert.True(t, model.IsErrRuntime(err))
}

func TestForkTaskRunner_NonCompetingCancelDoesNotWaitForBranch(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release, branchDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	fork := ForkTaskRunner{
		Task: &model.ForkTask{}, TaskName: "parallel",
		BranchRunners: []TaskRunner{forkBranchFunc(func(input interface{}, _ TaskSupport) (interface{}, error) {
			close(entered)
			<-release
			close(branchDone)
			return input, nil
		})},
	}
	finished := make(chan error, 1)
	go func() { _, err := fork.Run(nil, newTaskSupport(withContext(parent))); finished <- err }()
	defer func() {
		close(release)
		select {
		case <-branchDone:
		case <-time.After(time.Second):
			t.Error("branch did not exit after release")
		}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("branch did not start")
	}
	cancel()
	select {
	case err := <-finished:
		require.Error(t, err)
		assert.True(t, model.IsErrRuntime(err))
	case <-time.After(time.Second):
		t.Error("non-competing fork waited for a branch after cancellation")
	}
}

func TestWorkflowRunner_EndAcrossNestedScopes(t *testing.T) {
	for _, inner := range []string{
		"      do:\n        - stop:\n            set:\n              value: 7\n            then: end\n",
		"      for:\n        in: [1, 2]\n      do:\n        - stop:\n            set:\n              value: 7\n            then: end\n",
		"      do:\n        - value:\n            set:\n              value: 7\n        - stop:\n            switch:\n              - selected:\n                  when: '${ true }'\n                  then: end\n",
		"      fork:\n        branches:\n          - stop:\n              set:\n                value: 7\n              then: end\n",
	} {
		t.Run(inner, func(t *testing.T) {
			workflow := executionWorkflow(t, "do:\n  - scope:\n"+inner+"  - unwanted:\n      set:\n        value: 99\n")
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			output, err := runner.Run(nil)
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": float64(7)}, output)
		})
	}
}

func TestForkTaskRunner_OrderedScopedReferences(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - parallel:
      fork:
        branches:
          - first:
              set:
                reference: '${ $task.reference }'
          - second:
              set:
                reference: '${ $task.reference }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		map[string]interface{}{"reference": "/do/0/parallel/fork/branches/0/first"},
		map[string]interface{}{"reference": "/do/0/parallel/fork/branches/1/second"},
	}, output)
}

func TestWorkflowRunner_ExitNestedScope(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - scope:
      do:
        - stop:
            set:
              value: 7
            then: exit
        - unwanted:
            set:
              value: 8
  - after:
      set:
        value: '${ .value + 1 }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"value": float64(8)}, output)
}

func TestWorkflowRunner_EndAppliesWorkflowOutput(t *testing.T) {
	workflow := executionWorkflow(t, `output:
  as:
    final: '${ .value + 1 }'
do:
  - scope:
      do:
        - stop:
            set:
              value: 7
            then: end
  - unwanted:
      set:
        value: 99
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"final": float64(8)}, output)
}

func TestWorkflowRunner_SkippedTaskDoesNotRedirect(t *testing.T) {
	for _, directive := range []string{"exit", "end", "target", "missing"} {
		t.Run(directive, func(t *testing.T) {
			workflow := executionWorkflow(t, fmt.Sprintf(`do:
  - skipped:
      if: '${ false }'
      set:
        value: 99
      then: %s
  - expected:
      set:
        value: 1
      then: end
  - target:
      set:
        value: 88
`, directive))
			runner, err := NewDefaultRunner(workflow)
			require.NoError(t, err)
			output, err := runner.Run(nil)
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": float64(1)}, output)
		})
	}
}

func TestForkTaskRunner_RejectsUnsupportedBranchAtConstruction(t *testing.T) {
	branches := model.TaskList{{Key: "unsupported", Task: &model.TryTask{}}}
	_, err := NewForkTaskRunner("fork", &model.ForkTask{Fork: model.ForkTaskConfiguration{Branches: &branches}}, nil)
	require.ErrorContains(t, err, "unsupported task type")
}

func TestWorkflowRunner_ConditionUsesCurrentTaskMetadata(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - first:
      set:
        value: 1
  - checked:
      if: '${ $task.name == "checked" and $task.input.value == 1 and ($task | has("output") | not) }'
      set:
        value: 2
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"value": float64(2)}, output)
}

func TestWorkflowRunner_InputDoesNotSeePreviousTaskOutput(t *testing.T) {
	workflow := executionWorkflow(t, `do:
  - first:
      set:
        value: 1
  - checked:
      input:
        from:
          stale: '${ $task | has("output") }'
      set:
        stale: '${ .stale }'
`)
	runner, err := NewDefaultRunner(workflow)
	require.NoError(t, err)
	output, err := runner.Run(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"stale": false}, output)
}
