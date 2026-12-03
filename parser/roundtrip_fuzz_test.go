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

package parser

import (
	"encoding/json"
	"testing"
)

func FuzzWorkflowRoundTrip(f *testing.F) {
	f.Add([]byte("null"))
	f.Add([]byte("{}"))
	f.Add([]byte("{\"document\":{\"dsl\":\"1.0.0\",\"namespace\":\"tests\",\"name\":\"fuzz\",\"version\":\"1.0.0\"},\"do\":[{\"step\":{\"set\":{\"value\":1}}}]}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			return
		}
		workflow, err := FromJSONSource(data)
		if err != nil {
			return
		}
		encoded, err := json.Marshal(workflow)
		if err != nil {
			t.Fatalf("accepted workflow cannot be encoded: %v", err)
		}
		if _, err := FromJSONSource(encoded); err != nil {
			t.Fatalf("accepted workflow fails round trip: %v", err)
		}
	})
}
