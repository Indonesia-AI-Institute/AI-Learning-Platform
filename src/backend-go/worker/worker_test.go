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

type fakeClassifier struct {
	chats    []uuid.UUID
	lastTrys []bool
	err      error
}

func (f *fakeClassifier) Classify(_ context.Context, id uuid.UUID, lastTry bool) error {
	f.chats = append(f.chats, id)
	f.lastTrys = append(f.lastTrys, lastTry)
	return f.err
}

func TestMux(t *testing.T) {
	taskID := uuid.New()
	endBody, _ := json.Marshal(queue.TaskEnd{TaskID: taskID})
	chatID := uuid.New()
	chatBody, _ := json.Marshal(queue.ClassifyChat{ChatID: chatID})
	for _, tc := range []struct {
		name       string
		taskType   string
		payload    []byte
		sweepErr   error
		endErr     error
		icapErr    error
		lastTry    bool
		wantErr    bool
		wantSkip   bool // not retried
		wantSweeps int
		wantEnds   int
		wantICAP   int
	}{
		{name: "ping", taskType: queue.TypePing},
		{name: "sweep", taskType: queue.TypeTaskImageSweep, wantSweeps: 1},
		// Returned, so Asynq retries it with backoff.
		{name: "failed sweep", taskType: queue.TypeTaskImageSweep, sweepErr: errors.New("bucket down"), wantErr: true, wantSweeps: 1},
		{name: "task end", taskType: queue.TypeTaskEnd, payload: endBody, wantEnds: 1},
		{name: "failed task end is retried", taskType: queue.TypeTaskEnd, payload: endBody, endErr: errors.New("db down"), wantErr: true, wantEnds: 1},
		{name: "bad task end payload is not retried", taskType: queue.TypeTaskEnd, payload: []byte("{"), wantErr: true, wantSkip: true},
		{name: "classify chat", taskType: queue.TypeClassifyChat, payload: chatBody, wantICAP: 1},
		{name: "classify chat on its last try", taskType: queue.TypeClassifyChat, payload: chatBody, lastTry: true, wantICAP: 1},
		{name: "classify chat error is retried", taskType: queue.TypeClassifyChat, payload: chatBody, icapErr: errors.New("invalid output"), wantErr: true, wantICAP: 1},
		{name: "bad classify payload is not retried", taskType: queue.TypeClassifyChat, payload: []byte("{"), wantErr: true, wantSkip: true},
		{name: "unknown type", taskType: "nobody:handles", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := &fakeSweeper{err: tc.sweepErr}
			ends := &fakeEnder{err: tc.endErr}
			icap := &fakeClassifier{err: tc.icapErr}
			was := isLastTry
			isLastTry = func(context.Context) bool { return tc.lastTry }
			defer func() { isLastTry = was }()
			err := NewMux(images, ends, icap).ProcessTask(context.Background(), asynq.NewTask(tc.taskType, tc.payload))
			if (err != nil) != tc.wantErr || images.calls != tc.wantSweeps || len(ends.tasks) != tc.wantEnds ||
				len(icap.chats) != tc.wantICAP {
				t.Fatalf("err = %v, sweeps = %d, ends = %v, icap = %v", err, images.calls, ends.tasks, icap.chats)
			}
			if tc.wantICAP == 1 && (icap.chats[0] != chatID || icap.lastTrys[0] != tc.lastTry) {
				t.Errorf("classified %v last try %v, want %v %v", icap.chats[0], icap.lastTrys[0], chatID, tc.lastTry)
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
