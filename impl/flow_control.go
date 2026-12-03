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
	"errors"

	"github.com/open-workflow-specification/sdk-go/v4/model"
)

// workflowEnd unwinds nested scopes without classifying completion as failure.
// The workflow runner consumes it before applying the workflow output transform.
type workflowEnd struct{ output interface{} }

func (*workflowEnd) Error() string { return "workflow completed" }

func workflowEndOutput(err error) (interface{}, bool) {
	var end *workflowEnd
	if errors.As(err, &end) {
		return end.output, true
	}
	return nil, false
}

func wrapContextError(err error, taskName string) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return model.NewErrTimeout(err, taskName)
	}
	return model.NewErrRuntime(err, taskName)
}
