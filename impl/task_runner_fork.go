// Copyright 2025 The Open Workflow Specification Authors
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

	"github.com/open-workflow-specification/sdk-go/v4/model"
)

func NewForkTaskRunner(taskName string, task *model.ForkTask, workflowDef *model.Workflow) (*ForkTaskRunner, error) {
	if task == nil || task.Fork.Branches == nil {
		return nil, model.NewErrValidation(fmt.Errorf("invalid Fork task %s", taskName), taskName)
	}

	var runners []TaskRunner
	for i, branchItem := range *task.Fork.Branches {
		if branchItem == nil || branchItem.Task == nil {
			return nil, model.NewErrValidation(fmt.Errorf("invalid branch in Fork task %s", taskName), taskName)
		}
		if switchTask, ok := branchItem.Task.(*model.SwitchTask); ok {
			if switchTask == nil {
				return nil, model.NewErrValidation(fmt.Errorf("invalid switch branch in Fork task %s", taskName), taskName)
			}
		} else if _, err := NewTaskRunner(branchItem.Key, branchItem.Task, workflowDef); err != nil {
			return nil, err
		}
		branch := model.TaskList{branchItem}
		r, err := NewDoTaskRunner(&branch)
		if err != nil {
			return nil, err
		}
		r.nested = true
		r.scope = "/fork/branches"
		r.offset = i
		runners = append(runners, r)
	}

	return &ForkTaskRunner{
		Task:          task,
		TaskName:      taskName,
		BranchRunners: runners,
	}, nil
}

type ForkTaskRunner struct {
	Task          *model.ForkTask
	TaskName      string
	BranchRunners []TaskRunner
}

func (f ForkTaskRunner) GetTaskName() string {
	return f.TaskName
}

func (f ForkTaskRunner) Run(input interface{}, parentSupport TaskSupport) (interface{}, error) {
	parentCtx := parentSupport.GetContext()
	cancelCtx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	if err := parentCtx.Err(); err != nil {
		return nil, wrapContextError(err, f.TaskName)
	}
	n := len(f.BranchRunners)
	if n == 0 {
		return nil, model.NewErrValidation(fmt.Errorf("fork has no branches"), f.TaskName)
	}
	type branchResult struct {
		index  int
		output interface{}
		err    error
	}
	resultCh := make(chan branchResult, n)
	for i, runner := range f.BranchRunners {
		go func() {
			branchSupport := parentSupport.CloneWithContext(cancelCtx)
			if cancelCtx.Err() != nil {
				return
			}
			out, err := runner.Run(input, branchSupport)
			resultCh <- branchResult{index: i, output: out, err: err}
		}()
	}

	results := make([]interface{}, n)
	var firstError error
	for range n {
		var result branchResult
		select {
		case result = <-resultCh:
		case <-parentCtx.Done():
			return nil, wrapContextError(parentCtx.Err(), f.TaskName)
		}
		if err := parentCtx.Err(); err != nil {
			return nil, wrapContextError(err, f.TaskName)
		}
		if f.Task.Fork.Compete {
			return result.output, result.err
		}
		if output, ended := workflowEndOutput(result.err); ended {
			return output, result.err
		}
		if result.err != nil && firstError == nil {
			firstError = result.err
		}
		results[result.index] = result.output
	}
	if firstError != nil {
		return nil, firstError
	}
	return results, nil

}
