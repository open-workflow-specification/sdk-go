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

package expr

import (
	"context"
	"testing"
	"time"

	"github.com/open-workflow-specification/sdk-go/v4/impl/ctx"
	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTraverseAndEvaluate_CancelledContext(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := TraverseAndEvaluate("${ 1 + 1 }", nil, parent)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestTraverseAndEvaluate_DeadlineDuringEvaluation(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	// Finite, bounded-memory work also terminates on the baseline, which
	// ignores the deadline. No leaking goroutine or unbounded jq allocation.
	_, err := TraverseAndEvaluate("${ reduce range(0; 5000000) as $i (0; . + 1) }", nil, parent)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestTraverseAndEvaluate_NilVariableMap(t *testing.T) {
	workflowCtx, err := ctx.NewWorkflowContext(&model.Workflow{})
	require.NoError(t, err)
	workflowCtx.SetInstanceCtx(map[string]interface{}{"answer": 42})
	parent := ctx.WithWorkflowContext(context.Background(), workflowCtx)
	got, err := TraverseAndEvaluateWithVars("${ $context.answer }", nil, nil, parent)
	require.NoError(t, err)
	assert.Equal(t, 42, got)
}
