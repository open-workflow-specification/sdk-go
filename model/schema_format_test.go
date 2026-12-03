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

package model

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchema_PreservesExplicitFormat(t *testing.T) {
	var schema Schema
	require.NoError(t, json.Unmarshal([]byte(`{"format":"custom","document":{"type":"object"}}`), &schema))
	assert.Equal(t, "custom", schema.Format)
	data, err := json.Marshal(&schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"format":"custom","document":{"type":"object"}}`, string(data))
}

func TestSchema_RejectsNonStringFormat(t *testing.T) {
	var schema Schema
	assert.Error(t, json.Unmarshal([]byte(`{"format":42,"document":{"type":"object"}}`), &schema))
}

func TestSchema_ConcurrentMarshalDoesNotMutate(t *testing.T) {
	schema := &Schema{Document: map[string]interface{}{"type": "object"}}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			data, err := json.Marshal(schema)
			if assert.NoError(t, err) {
				assert.JSONEq(t, `{"format":"json","document":{"type":"object"}}`, string(data))
			}
		}()
	}
	close(start)
	wg.Wait()
	assert.Empty(t, schema.Format, "marshalling must not change the shared definition")
}
