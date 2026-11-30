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

func TestTraverseAndEvaluate_PreservesNestedTemplate(t *testing.T) {
	template := map[string]interface{}{
		"nested": []interface{}{map[string]interface{}{"value": "${ .value }"}},
	}
	for _, value := range []string{"first", "second"} {
		output, err := TraverseAndEvaluate(template, map[string]interface{}{"value": value}, context.Background())
		require.NoError(t, err)
		assert.Equal(t, map[string]interface{}{
			"nested": []interface{}{map[string]interface{}{"value": value}},
		}, output)
	}
	assert.Equal(t, "${ .value }", template["nested"].([]interface{})[0].(map[string]interface{})["value"])
}

func TestTraverseAndEvaluate_PreservesTemplateAfterError(t *testing.T) {
	template := []interface{}{"${ .value }", "${ .required | length }"}
	_, err := TraverseAndEvaluate(template, map[string]interface{}{"value": "first", "required": true}, context.Background())
	require.Error(t, err)
	output, err := TraverseAndEvaluate(template, map[string]interface{}{"value": "second", "required": "ok"}, context.Background())
	require.NoError(t, err)
	assert.Equal(t, []interface{}{"second", 2}, output)
}

func TestTraverseAndEvaluate_SharedTemplate(t *testing.T) {
	template := map[string]interface{}{"value": "${ .value }"}
	for _, value := range []string{"first", "second", "third", "fourth"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			output, err := TraverseAndEvaluate(template, map[string]interface{}{"value": value}, context.Background())
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"value": value}, output)
		})
	}
}
