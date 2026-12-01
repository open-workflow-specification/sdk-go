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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/open-workflow-specification/sdk-go/v4/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dummyRunner simulates a TaskRunner that returns its name after an optional delay.
type dummyRunner struct {
	name  string
	delay time.Duration
}

func (d *dummyRunner) GetTaskName() string {
	return d.name
}

func (d *dummyRunner) Run(input interface{}, ts TaskSupport) (interface{}, error) {
	select {
	case <-ts.GetContext().Done():
		// canceled
		return nil, ts.GetContext().Err()
	case <-time.After(d.delay):
		// complete after delay
		return d.name, nil
	}
}

func TestForkTaskRunner_NonCompete(t *testing.T) {
	// Prepare a TaskSupport with a background context
	ts := newTaskSupport(withContext(context.Background()))

	// Two branches that complete immediately
	branches := []TaskRunner{
		&dummyRunner{name: "r1", delay: 0},
		&dummyRunner{name: "r2", delay: 0},
	}
	fork := ForkTaskRunner{
		Task: &model.ForkTask{
			Fork: model.ForkTaskConfiguration{
				Compete: false,
			},
		},
		TaskName:      "fork",
		BranchRunners: branches,
	}

	output, err := fork.Run("in", ts)
	assert.NoError(t, err)

	results, ok := output.([]interface{})
	assert.True(t, ok, "expected output to be []interface{}")
	assert.Equal(t, []interface{}{"r1", "r2"}, results)
}

func TestForkTaskRunner_Compete(t *testing.T) {
	// Prepare a TaskSupport with a background context
	ts := newTaskSupport(withContext(context.Background()))

	// One fast branch and one slow branch
	branches := []TaskRunner{
		&dummyRunner{name: "fast", delay: 10 * time.Millisecond},
		&dummyRunner{name: "slow", delay: 50 * time.Millisecond},
	}
	fork := ForkTaskRunner{
		Task: &model.ForkTask{
			Fork: model.ForkTaskConfiguration{
				Compete: true,
			},
		},
		TaskName:      "fork",
		BranchRunners: branches,
	}

	start := time.Now()
	output, err := fork.Run("in", ts)
	elapsed := time.Since(start)

	assert.NoError(t, err)
	assert.Equal(t, "fast", output)
	// ensure compete returns before the slow branch would finish
	assert.Less(t, elapsed, 50*time.Millisecond, "compete should cancel the slow branch")
}

type forkBranchFunc func(interface{}, TaskSupport) (interface{}, error)

func (f forkBranchFunc) Run(input interface{}, support TaskSupport) (interface{}, error) {
	return f(input, support)
}

func (f forkBranchFunc) GetTaskName() string { return "branch" }

func TestForkTaskRunner_CompeteCancelledParent(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		name := "cancelled"
		if deadline {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			parent, cancel := context.WithCancel(context.Background())
			if deadline {
				cancel()
				parent, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			} else {
				cancel()
			}
			defer cancel()
			fork := ForkTaskRunner{
				Task:          &model.ForkTask{Fork: model.ForkTaskConfiguration{Compete: true}},
				TaskName:      "fork",
				BranchRunners: []TaskRunner{&dummyRunner{name: "branch", delay: 0}},
			}
			finished := make(chan error, 1)
			go func() {
				output, err := fork.Run("input", newTaskSupport(withContext(parent)))
				if output != nil {
					finished <- errors.New("cancelled fork returned an output")
					return
				}
				finished <- err
			}()
			select {
			case err := <-finished:
				require.Error(t, err)
				if deadline {
					assert.True(t, model.IsErrTimeout(err))
				} else {
					assert.True(t, model.IsErrRuntime(err))
				}
				assert.ErrorContains(t, err, parent.Err().Error())
			case <-time.After(2 * time.Second):
				t.Fatal("competing fork did not return after its parent context was done")
			}
		})
	}
}

func TestForkTaskRunner_CompeteCancellationDoesNotWaitForBranch(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	fork := ForkTaskRunner{
		Task:     &model.ForkTask{Fork: model.ForkTaskConfiguration{Compete: true}},
		TaskName: "fork",
		BranchRunners: []TaskRunner{forkBranchFunc(func(_ interface{}, _ TaskSupport) (interface{}, error) {
			close(started)
			<-release
			return "late result", nil
		})},
	}
	finished := make(chan error, 1)
	go func() {
		_, err := fork.Run("input", newTaskSupport(withContext(parent)))
		finished <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("branch did not start")
	}
	cancel()
	select {
	case err := <-finished:
		require.Error(t, err)
		assert.True(t, model.IsErrRuntime(err))
	case <-time.After(2 * time.Second):
		t.Fatal("competing fork waited for a branch after cancellation")
	}
}

func TestForkTaskRunner_CompeteWinnerCancelsLoser(t *testing.T) {
	for i := 0; i < 100; i++ {
		loserStarted := make(chan struct{})
		loserStopped := make(chan struct{})
		fork := ForkTaskRunner{
			Task:     &model.ForkTask{Fork: model.ForkTaskConfiguration{Compete: true}},
			TaskName: "fork",
			BranchRunners: []TaskRunner{
				forkBranchFunc(func(_ interface{}, _ TaskSupport) (interface{}, error) {
					<-loserStarted
					return "winner", nil
				}),
				forkBranchFunc(func(_ interface{}, support TaskSupport) (interface{}, error) {
					close(loserStarted)
					defer close(loserStopped)
					<-support.GetContext().Done()
					return nil, support.GetContext().Err()
				}),
			},
		}
		output, err := fork.Run("input", newTaskSupport())
		require.NoError(t, err, "loser cancellation must not replace the winning result")
		assert.Equal(t, "winner", output)
		select {
		case <-loserStopped:
		case <-time.After(2 * time.Second):
			t.Fatal("losing branch was not cancelled")
		}
	}
}

func TestForkTaskRunner_CompeteFailureCancelsOtherBranch(t *testing.T) {
	otherStarted := make(chan struct{})
	otherStopped := make(chan struct{})
	branchError := errors.New("branch failed")
	fork := ForkTaskRunner{
		Task:     &model.ForkTask{Fork: model.ForkTaskConfiguration{Compete: true}},
		TaskName: "fork",
		BranchRunners: []TaskRunner{
			forkBranchFunc(func(_ interface{}, _ TaskSupport) (interface{}, error) {
				<-otherStarted
				return nil, branchError
			}),
			forkBranchFunc(func(_ interface{}, support TaskSupport) (interface{}, error) {
				close(otherStarted)
				defer close(otherStopped)
				<-support.GetContext().Done()
				return nil, support.GetContext().Err()
			}),
		},
	}
	output, err := fork.Run("input", newTaskSupport())
	assert.Nil(t, output)
	assert.ErrorIs(t, err, branchError)
	select {
	case <-otherStopped:
	case <-time.After(2 * time.Second):
		t.Fatal("other branch was not cancelled after failure")
	}
}
