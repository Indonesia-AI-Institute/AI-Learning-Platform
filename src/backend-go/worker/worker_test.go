package worker

import (
	"context"
	"errors"
	"testing"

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

func TestMux(t *testing.T) {
	for _, tc := range []struct {
		name       string
		taskType   string
		sweepErr   error
		wantErr    bool
		wantSweeps int
	}{
		{"ping", queue.TypePing, nil, false, 0},
		{"sweep", queue.TypeTaskImageSweep, nil, false, 1},
		// Returned, so Asynq retries it with backoff.
		{"failed sweep", queue.TypeTaskImageSweep, errors.New("bucket down"), true, 1},
		{"unknown type", "nobody:handles", nil, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := &fakeSweeper{err: tc.sweepErr}
			err := NewMux(images).ProcessTask(context.Background(), asynq.NewTask(tc.taskType, nil))
			if (err != nil) != tc.wantErr || images.calls != tc.wantSweeps {
				t.Errorf("err = %v, sweeps = %d", err, images.calls)
			}
		})
	}
}
