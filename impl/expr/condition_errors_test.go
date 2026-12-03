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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTraverseAndEvaluateBool_Errors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expression string
		message    string
	}{
		{"parse", "${ .value( }", "failed to parse jq expression"},
		{"compile", "${ $missing }", "failed to compile jq expression"},
		{"runtime", `${ error("condition failed") }`, "condition failed"},
		{"no result", "${ empty }", "no result from jq evaluation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := TraverseAndEvaluateBool(tc.expression, nil, context.Background())
			require.ErrorContains(t, err, tc.message)
			assert.False(t, result)
		})
	}
}

func TestTraverseAndEvaluateBool_Controls(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expression string
		want       bool
	}{
		{"true", "${ true }", true},
		{"false", "${ false }", false},
		{"empty condition", "", false},
		{"nonboolean null", "${ null }", false},
		{"nonboolean number", "${ 42 }", false},
		{"nonboolean string", `${ "true" }`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := TraverseAndEvaluateBool(tc.expression, nil, context.Background())
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}
}
