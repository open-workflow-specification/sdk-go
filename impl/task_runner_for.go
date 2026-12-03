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
	"reflect"
	"strings"

	"github.com/open-workflow-specification/sdk-go/v4/impl/ctx"
	"github.com/open-workflow-specification/sdk-go/v4/impl/expr"
	"github.com/open-workflow-specification/sdk-go/v4/model"
)

const (
	forTaskDefaultEach = "$item"
	forTaskDefaultAt   = "$index"
)

func NewForTaskRunner(taskName string, task *model.ForTask) (*ForTaskRunner, error) {
	if task == nil || task.Do == nil {
		return nil, model.NewErrValidation(fmt.Errorf("invalid For task %s", taskName), taskName)
	}

	doRunner, err := NewDoTaskRunner(task.Do)
	if err != nil {
		return nil, err
	}
	doRunner.nested = true

	return &ForTaskRunner{
		Task:     task,
		TaskName: taskName,
		DoRunner: doRunner,
	}, nil
}

type ForTaskRunner struct {
	Task     *model.ForTask
	TaskName string
	DoRunner *DoTaskRunner
}

func (f *ForTaskRunner) Run(input interface{}, taskSupport TaskSupport) (interface{}, error) {
	each := sanitizeForVariable(f.Task.For.Each, forTaskDefaultEach)
	at := sanitizeForVariable(f.Task.For.At, forTaskDefaultAt)
	restore := make(map[string]interface{})
	if workflowCtx, err := ctx.GetWorkflowContext(taskSupport.GetContext()); err == nil {
		vars := workflowCtx.GetVars()
		for _, name := range []string{each, at} {
			if value, ok := vars[name]; ok {
				restore[name] = value
			}
		}
	}
	defer func() {
		taskSupport.RemoveLocalExprVars(each, at)
		taskSupport.AddLocalExprVars(restore)
	}()
	var inValue interface{}
	if f.Task.For.In != nil {
		inValue = f.Task.For.In.GetValue()
	}
	in, err := expr.TraverseAndEvaluate(inValue, input, taskSupport.GetContext())
	if err != nil {
		return nil, model.NewErrExpression(err, f.TaskName)
	}

	forOutput := input
	rv := reflect.ValueOf(in)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if contextErr := taskSupport.GetContext().Err(); contextErr != nil {
				return nil, wrapContextError(contextErr, f.TaskName)
			}
			item := rv.Index(i).Interface()

			if forOutput, err = f.processForItem(i, item, taskSupport, forOutput, each, at); err != nil {
				return nil, err
			}
			if f.Task.While != "" {
				whileIsTrue, err := expr.TraverseAndEvaluateBool(f.Task.While, forOutput, taskSupport.GetContext())
				if err != nil {
					return nil, model.NewErrExpression(err, f.TaskName)
				}
				if !whileIsTrue {
					break
				}
			}
		}
	case reflect.Invalid:
		return input, nil
	default:
		if forOutput, err = f.processForItem(0, in, taskSupport, forOutput, each, at); err != nil {
			return nil, err
		}
	}

	return forOutput, nil
}

func (f *ForTaskRunner) processForItem(idx int, item interface{}, taskSupport TaskSupport, forOutput interface{}, each, at string) (interface{}, error) {
	forVars := map[string]interface{}{
		at:   idx,
		each: item,
	}
	// Instead of Set, we Add since other tasks in this very same context might be adding variables to the context
	taskSupport.AddLocalExprVars(forVars)
	// output from previous iterations are merged together
	var err error
	forOutput, err = f.DoRunner.Run(forOutput, taskSupport)
	if err != nil {
		return nil, err
	}

	return forOutput, nil
}

func sanitizeForVariable(name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fallback
	}
	if !strings.HasPrefix(name, "$") {
		name = "$" + name
	}
	return name
}

func (f *ForTaskRunner) GetTaskName() string {
	return f.TaskName
}
