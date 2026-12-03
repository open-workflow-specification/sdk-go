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
	"fmt"
	"time"

	"github.com/open-workflow-specification/sdk-go/v4/impl/expr"
	"github.com/open-workflow-specification/sdk-go/v4/impl/utils"

	"github.com/open-workflow-specification/sdk-go/v4/impl/ctx"
	"github.com/open-workflow-specification/sdk-go/v4/model"
)

// NewTaskRunner creates a TaskRunner instance based on the task type.
func NewTaskRunner(taskName string, task model.Task, workflowDef *model.Workflow) (TaskRunner, error) {
	switch t := task.(type) {
	case *model.SetTask:
		return NewSetTaskRunner(taskName, t)
	case *model.RaiseTask:
		return NewRaiseTaskRunner(taskName, t, workflowDef)
	case *model.DoTask:
		if t == nil {
			return nil, model.NewErrValidation(fmt.Errorf("invalid Do task %s", taskName), taskName)
		}
		runner, err := NewDoTaskRunner(t.Do)
		if err == nil {
			runner.nested = true
			runner.name = taskName
		}
		return runner, err
	case *model.ForTask:
		return NewForTaskRunner(taskName, t)
	case *model.CallHTTP:
		return NewCallHttpRunner(taskName, t)
	case *model.ForkTask:
		return NewForkTaskRunner(taskName, t, workflowDef)
	case *model.WaitTask:
		return NewWaitTaskRunner(taskName, t)
	default:
		return nil, fmt.Errorf("unsupported task type '%T' for task '%s'", t, taskName)
	}
}

func NewDoTaskRunner(taskList *model.TaskList) (*DoTaskRunner, error) {
	return &DoTaskRunner{
		TaskList: taskList,
	}, nil
}

type DoTaskRunner struct {
	TaskList *model.TaskList
	nested   bool
	scope    string
	offset   int
	name     string
}

func (d *DoTaskRunner) Run(input interface{}, taskSupport TaskSupport) (output interface{}, err error) {
	if d.TaskList == nil || len(*d.TaskList) == 0 {
		return input, nil
	}
	if d.nested {
		restore := ctx.PushTaskContext(taskSupport.GetContext())
		defer func() {
			_, ended := workflowEndOutput(err)
			if err == nil || ended {
				restore()
			}
		}()
	}
	return d.runTasks(input, taskSupport)
}

func (d *DoTaskRunner) GetTaskName() string {
	return d.name
}

// runTasks runs all defined tasks sequentially.
func (d *DoTaskRunner) runTasks(input interface{}, taskSupport TaskSupport) (output interface{}, err error) {
	output = input
	if d.TaskList == nil {
		return output, nil
	}

	idx := 0
	currentTask := (*d.TaskList)[idx]
	scope := d.scope
	if scope == "" {
		scope = "/do"
	}
	if d.nested {
		scope = taskSupport.GetTaskReference() + scope
	}

	for currentTask != nil {
		if contextErr := taskSupport.GetContext().Err(); contextErr != nil {
			return nil, wrapContextError(contextErr, currentTask.Key)
		}
		if scoped, ok := taskSupport.(interface{ ClearTaskContext() }); ok {
			scoped.ClearTaskContext()
		}
		if err = taskSupport.SetTaskDef(currentTask); err != nil {
			return nil, err
		}
		reference := fmt.Sprintf("%s/%d/%s", scope, idx+d.offset, escapeJSONPointerToken(currentTask.Key))
		if err = setTaskReference(taskSupport, currentTask.Key, reference); err != nil {
			return nil, err
		}
		taskSupport.SetTaskName(currentTask.Key)
		taskSupport.SetTaskRawInput(input)

		if shouldRun, err := d.shouldRunTask(input, taskSupport, currentTask); err != nil {
			return output, err
		} else if !shouldRun {
			idx++
			if idx >= len(*d.TaskList) {
				return output, nil
			}
			currentTask = (*d.TaskList)[idx]
			continue
		}

		taskSupport.SetTaskStatus(currentTask.Key, ctx.PendingStatus)

		// Check if this task is a SwitchTask and handle it
		if switchTask, ok := currentTask.Task.(*model.SwitchTask); ok {
			var flowDirective *model.FlowDirective
			runner := &switchTaskRunner{
				name: currentTask.Key,
				run: func(in interface{}, support TaskSupport) (interface{}, error) {
					var runErr error
					flowDirective, runErr = d.evaluateSwitchTask(in, support, currentTask.Key, switchTask)
					return in, runErr
				},
			}
			output, err = d.runTask(input, taskSupport, runner, currentTask)
			if err != nil {
				taskSupport.SetTaskStatus(currentTask.Key, ctx.FaultedStatus)
				return output, err
			}
			taskSupport.SetTaskStatus(currentTask.Key, ctx.CompletedStatus)
			input = utils.DeepCloneValue(output)
			if flowDirective.Value == string(model.FlowDirectiveEnd) {
				return output, &workflowEnd{output: output}
			}
			if flowDirective.Value == string(model.FlowDirectiveExit) {
				return output, nil
			}

			if flowDirective.Value == string(model.FlowDirectiveContinue) {
				idx++
				if idx >= len(*d.TaskList) {
					return output, nil
				}
				currentTask = (*d.TaskList)[idx]
				continue
			}

			// Process FlowDirective: update idx/currentTask accordingly
			idx, currentTask = d.TaskList.KeyAndIndex(flowDirective.Value)
			if currentTask == nil {
				return nil, fmt.Errorf("flow directive target '%s' not found", flowDirective.Value)
			}
			continue
		}

		runner, err := NewTaskRunner(currentTask.Key, currentTask.Task, taskSupport.GetWorkflowDef())
		if err != nil {
			return output, err
		}

		taskSupport.SetTaskStatus(currentTask.Key, ctx.RunningStatus)
		if output, err = d.runTask(input, taskSupport, runner, currentTask); err != nil {
			if endedOutput, ended := workflowEndOutput(err); ended {
				taskSupport.SetTaskStatus(currentTask.Key, ctx.CompletedStatus)
				return endedOutput, err
			}
			taskSupport.SetTaskStatus(currentTask.Key, ctx.FaultedStatus)
			return output, err
		}

		taskSupport.SetTaskStatus(currentTask.Key, ctx.CompletedStatus)
		if then := currentTask.GetBase().Then; then != nil && then.Value == string(model.FlowDirectiveEnd) {
			return output, &workflowEnd{output: output}
		}
		input = utils.DeepCloneValue(output)
		idx, currentTask = d.TaskList.Next(idx)
	}

	return output, nil
}

func setTaskReference(support TaskSupport, name, reference string) error {
	if scoped, ok := support.(interface{ SetTaskReference(string) }); ok {
		scoped.SetTaskReference(reference)
		return nil
	}
	return support.SetTaskReferenceFromName(name)
}

type switchTaskRunner struct {
	name string
	run  func(interface{}, TaskSupport) (interface{}, error)
}

func (r *switchTaskRunner) Run(input interface{}, support TaskSupport) (interface{}, error) {
	return r.run(input, support)
}

func (r *switchTaskRunner) GetTaskName() string { return r.name }

func (d *DoTaskRunner) shouldRunTask(input interface{}, taskSupport TaskSupport, task *model.TaskItem) (bool, error) {
	if task.GetBase().If != nil {
		output, err := expr.TraverseAndEvaluateBool(task.GetBase().If.String(), input, taskSupport.GetContext())
		if err != nil {
			return false, model.NewErrExpression(err, task.Key)
		}
		return output, nil
	}
	return true, nil
}

func (d *DoTaskRunner) evaluateSwitchTask(input interface{}, taskSupport TaskSupport, taskKey string, switchTask *model.SwitchTask) (*model.FlowDirective, error) {
	var defaultThen *model.FlowDirective
	for _, switchItem := range switchTask.Switch {
		for _, switchCase := range switchItem {
			if switchCase.When == nil {
				defaultThen = switchCase.Then
				continue
			}
			result, err := expr.TraverseAndEvaluateBool(model.NormalizeExpr(switchCase.When.String()), input, taskSupport.GetContext())
			if err != nil {
				return nil, model.NewErrExpression(err, taskKey)
			}
			if result {
				if switchCase.Then == nil {
					return nil, model.NewErrExpression(fmt.Errorf("missing 'then' directive in matched switch case"), taskKey)
				}
				return switchCase.Then, nil
			}
		}
	}
	if defaultThen != nil {
		return defaultThen, nil
	}
	return nil, model.NewErrExpression(fmt.Errorf("no matching switch case"), taskKey)
}

// runTask executes an individual task.
func (d *DoTaskRunner) runTask(input interface{}, taskSupport TaskSupport, runner TaskRunner, item *model.TaskItem) (output interface{}, err error) {
	task := item.GetBase()
	taskName := item.Key

	taskSupport.SetTaskStartedAt(time.Now())

	if task.Input != nil {
		if input, err = d.processTaskInput(task, input, taskSupport, taskName); err != nil {
			return nil, err
		}
	}

	output, err = runner.Run(input, taskSupport)
	if err != nil {
		return nil, err
	}

	taskSupport.SetTaskRawOutput(output)

	if output, err = d.processTaskOutput(task, output, taskSupport, taskName); err != nil {
		return nil, err
	}

	if err = d.processTaskExport(task, output, taskSupport, taskName); err != nil {
		return nil, err
	}

	return output, nil
}

// processTaskInput processes task input validation and transformation.
func (d *DoTaskRunner) processTaskInput(task *model.TaskBase, taskInput interface{}, taskSupport TaskSupport, taskName string) (output interface{}, err error) {
	if task.Input == nil {
		return taskInput, nil
	}

	if err = utils.ValidateSchema(taskInput, task.Input.Schema, taskName); err != nil {
		return nil, err
	}

	if output, err = expr.TraverseAndEvaluateObj(task.Input.From, taskInput, taskName, taskSupport.GetContext()); err != nil {
		return nil, err
	}

	return output, nil
}

// processTaskOutput processes task output validation and transformation.
func (d *DoTaskRunner) processTaskOutput(task *model.TaskBase, taskOutput interface{}, taskSupport TaskSupport, taskName string) (output interface{}, err error) {
	if task.Output == nil {
		return taskOutput, nil
	}

	if output, err = expr.TraverseAndEvaluateObj(task.Output.As, taskOutput, taskName, taskSupport.GetContext()); err != nil {
		return nil, err
	}

	if err = utils.ValidateSchema(output, task.Output.Schema, taskName); err != nil {
		return nil, err
	}

	return output, nil
}

func (d *DoTaskRunner) processTaskExport(task *model.TaskBase, taskOutput interface{}, taskSupport TaskSupport, taskName string) (err error) {
	if task.Export == nil {
		return nil
	}

	output, err := expr.TraverseAndEvaluateObj(task.Export.As, taskOutput, taskName, taskSupport.GetContext())
	if err != nil {
		return err
	}

	if err = utils.ValidateSchema(output, task.Export.Schema, taskName); err != nil {
		return err
	}

	taskSupport.SetWorkflowInstanceCtx(output)

	return nil
}
