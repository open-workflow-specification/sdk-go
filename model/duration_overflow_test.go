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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDurationToTime_InlineOverflow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   DurationInline
		invalid bool
	}{
		{"days fit", DurationInline{Days: 106751}, false},
		{"days overflow", DurationInline{Days: 106752}, true},
		{"hours fit", DurationInline{Hours: 2562047}, false},
		{"hours overflow", DurationInline{Hours: 2562048}, true},
		{"minutes overflow", DurationInline{Minutes: 153722868}, true},
		{"sum fits", DurationInline{Days: 106751, Hours: 23, Minutes: 47, Seconds: 16, Milliseconds: 854}, false},
		{"sum overflows", DurationInline{Days: 106751, Hours: 23, Minutes: 47, Seconds: 16, Milliseconds: 855}, true},
		{"negative", DurationInline{Seconds: -1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DurationToTime(&Duration{Value: tc.value}, time.Time{})
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Positive(t, int64(got))
		})
	}
}
