package worker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

type fakeSweeper struct {
	calls int
	err   error
}

func (f *fakeSweeper) Sweep(context.Context) (int, error) {
	f.calls++
	return 2, f.err
}

type fakeEnder struct {
	tasks []uuid.UUID
	err   error
}

func (f *fakeEnder) Process(_ context.Context, id uuid.UUID) (int, error) {
	f.tasks = append(f.tasks, id)
	return 3, f.err
}

func TestMux(t *testing.T) {
	taskID := uuid.New()
	endBody, _ := json.Marshal(queue.TaskEnd{TaskID: taskID})
	for _, tc := range []struct {
		name       string
		taskType   string
		payload    []byte
		sweepErr   error
		endErr     error
		wantErr    bool
		wantSkip   bool // not retried
		wantSweeps int
		wantEnds   int
	}{
		{name: "ping", taskType: queue.TypePing},
		{name: "sweep", taskType: queue.TypeTaskImageSweep, wantSweeps: 1},
		// Returned, so Asynq retries it with backoff.
		{name: "failed sweep", taskType: queue.TypeTaskImageSweep, sweepErr: errors.New("bucket down"), wantErr: true, wantSweeps: 1},
		{name: "task end", taskType: queue.TypeTaskEnd, payload: endBody, wantEnds: 1},
		{name: "failed task end is retried", taskType: queue.TypeTaskEnd, payload: endBody, endErr: errors.New("db down"), wantErr: true, wantEnds: 1},
		{name: "bad task end payload is not retried", taskType: queue.TypeTaskEnd, payload: []byte("{"), wantErr: true, wantSkip: true},
		{name: "unknown type", taskType: "nobody:handles", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := &fakeSweeper{err: tc.sweepErr}
			ends := &fakeEnder{err: tc.endErr}
			err := NewMux(images, ends).ProcessTask(context.Background(), asynq.NewTask(tc.taskType, tc.payload))
			if (err != nil) != tc.wantErr || images.calls != tc.wantSweeps || len(ends.tasks) != tc.wantEnds {
				t.Fatalf("err = %v, sweeps = %d, ends = %v", err, images.calls, ends.tasks)
			}
			if errors.Is(err, asynq.SkipRetry) != tc.wantSkip {
				t.Errorf("skip retry = %v, want %v", errors.Is(err, asynq.SkipRetry), tc.wantSkip)
			}
			if tc.wantEnds == 1 && ends.tasks[0] != taskID {
				t.Errorf("task %v, want %v", ends.tasks[0], taskID)
			}
		})
	}
}
