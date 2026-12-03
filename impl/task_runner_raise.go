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

	"github.com/open-workflow-specification/sdk-go/v4/impl/expr"
	"github.com/open-workflow-specification/sdk-go/v4/model"
)

func NewRaiseTaskRunner(taskName string, task *model.RaiseTask, workflowDef *model.Workflow) (*RaiseTaskRunner, error) {
	if task == nil {
		return nil, model.NewErrValidation(fmt.Errorf("invalid RaiseTask %s", taskName), taskName)
	}
	definition, err := resolveErrorDefinition(task, workflowDef)
	if err != nil {
		return nil, err
	}

	if definition == nil || definition.Type == nil {
		return nil, model.NewErrValidation(fmt.Errorf("no raise configuration provided for RaiseTask %s", taskName), taskName)
	}
	return &RaiseTaskRunner{
		Task:       task,
		TaskName:   taskName,
		definition: definition,
	}, nil
}

func resolveErrorDefinition(t *model.RaiseTask, workflowDef *model.Workflow) (*model.Error, error) {
	if t.Raise.Error.Ref != nil {
		notFoundErr := model.NewErrValidation(fmt.Errorf("%v error definition not found in 'uses'", t.Raise.Error.Ref), "")
		if workflowDef != nil && workflowDef.Use != nil && workflowDef.Use.Errors != nil {
			definition, ok := workflowDef.Use.Errors[*t.Raise.Error.Ref]
			if !ok {
				return nil, notFoundErr
			}
			return definition, nil
		}
		return nil, notFoundErr
	}
	return t.Raise.Error.Definition, nil
}

type RaiseTaskRunner struct {
	Task       *model.RaiseTask
	TaskName   string
	definition *model.Error
}

func (r *RaiseTaskRunner) Run(input interface{}, taskSupport TaskSupport) (output interface{}, err error) {
	definition := r.definition
	if definition == nil {
		if r.Task == nil {
			return nil, model.NewErrValidation(fmt.Errorf("invalid RaiseTask %s", r.TaskName), r.TaskName)
		}
		definition, err = resolveErrorDefinition(r.Task, taskSupport.GetWorkflowDef())
		if err != nil {
			return nil, err
		}
		if definition == nil || definition.Type == nil {
			return nil, model.NewErrValidation(fmt.Errorf("no error definition for RaiseTask %s", r.TaskName), r.TaskName)
		}
	}
	// Instantiate an error for this execution. Reusable definitions must remain
	// immutable across sequential and concurrent workflow instances.
	raised := *definition
	typeResult, err := expr.TraverseAndEvaluate(raised.Type.String(), input, taskSupport.GetContext())
	if err != nil {
		return nil, model.NewErrExpression(err, r.TaskName)
	}
	errorType, ok := typeResult.(string)
	if !ok {
		return nil, model.NewErrExpression(fmt.Errorf("error type must evaluate to a string"), r.TaskName)
	}
	raised.Type = model.NewUriTemplate(errorType)
	if raised.Detail != nil {
		value, err := expr.TraverseAndEvaluateObj(raised.Detail.AsObjectOrRuntimeExpr(), input, r.TaskName, taskSupport.GetContext())
		if err != nil {
			return nil, err
		}
		raised.Detail = model.NewStringOrRuntimeExpr(fmt.Sprint(value))
	}
	if raised.Title != nil {
		value, err := expr.TraverseAndEvaluateObj(raised.Title.AsObjectOrRuntimeExpr(), input, r.TaskName, taskSupport.GetContext())
		if err != nil {
			return nil, err
		}
		raised.Title = model.NewStringOrRuntimeExpr(fmt.Sprint(value))
	}
	raised.Instance = &model.JsonPointerOrRuntimeExpression{Value: taskSupport.GetTaskReference()}
	return input, &raised
}

func (r *RaiseTaskRunner) GetTaskName() string {
	return r.TaskName
}
