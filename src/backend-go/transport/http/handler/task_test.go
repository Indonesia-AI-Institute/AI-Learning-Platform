package handler

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
)

// A student's task carries their own status and chat (S-4, D-024); a
// teacher's has neither key. The service fills TaskView.My; this checks it
// reaches the JSON, on the list and on the detail.
func TestTaskViewResponse(t *testing.T) {
	chat := uuid.New()
	class := &model.Class{ID: uuid.New(), Name: "Physics", StartDate: time.Now().AddDate(0, 0, -1), EndDate: time.Now().AddDate(0, 0, 10)}
	task := model.Task{ID: uuid.New(), Title: "Friction", ClassID: class.ID}
	for _, tc := range []struct {
		name       string
		my         *service.TaskChat
		wantStatus any
		wantChat   any
	}{
		{"teacher: no keys", nil, nil, nil},
		{"student, not started", &service.TaskChat{Status: model.ChatNotStarted}, "not_started", nil},
		{"student, in progress", &service.TaskChat{Status: model.ChatInProgress, ChatID: &chat}, "in_progress", chat.String()},
		{"student, completed", &service.TaskChat{Status: model.ChatCompleted, ChatID: &chat}, "completed", chat.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := service.TaskView{Task: task, Class: class, My: tc.my}
			for _, form := range []struct {
				name string
				resp model.TaskResponse
			}{
				{"detail", taskViewResponse(&v)},
				{"list", taskList([]service.TaskView{v})[0]},
			} {
				raw, err := json.Marshal(form.resp)
				if err != nil {
					t.Fatal(err)
				}
				var got map[string]any
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got["my_status"] != tc.wantStatus {
					t.Errorf("%s: my_status = %v, want %v", form.name, got["my_status"], tc.wantStatus)
				}
				if got["my_chat_id"] != tc.wantChat {
					t.Errorf("%s: my_chat_id = %v, want %v", form.name, got["my_chat_id"], tc.wantChat)
				}
			}
		})
	}
}
