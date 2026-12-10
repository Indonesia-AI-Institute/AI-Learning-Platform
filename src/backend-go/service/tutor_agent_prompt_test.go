package service

import (
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func strp(s string) *string { return &s }

// The prompt is what the admin screen's "Preview the full prompt" shows: a
// context paragraph the platform adds, then each section under its heading.
// Empty sections are left out, a task without instructions says nothing
// about them, and placeholders are filled in one pass over the sections
// only, so a task description containing "{student_name}" is passed
// through as the teacher wrote it.
func TestAssemblePrompt(t *testing.T) {
	cases := []struct {
		name  string
		agent *model.TutorAgent
		ctx   PromptContext
		want  string
	}{
		{
			name: "full agent",
			agent: &model.TutorAgent{
				Persona:       "You are a patient tutor.",
				Approach:      "Ask one guiding question at a time.",
				Guardrails:    "Never write the assignment.",
				ResponseStyle: "At most four sentences.",
			},
			ctx: PromptContext{ClassName: "Physics 11", TaskTitle: "Newton's laws", TaskInstructions: strp("Explain the second law."), StudentName: "Alya"},
			want: "Context\n" +
				`You are tutoring a student in the class "Physics 11" on the task "Newton's laws". ` +
				"Task instructions: Explain the second law." +
				"\n\n## Persona\nYou are a patient tutor." +
				"\n\n## Teaching approach\nAsk one guiding question at a time." +
				"\n\n## Guardrails\nNever write the assignment." +
				"\n\n## Response style\nAt most four sentences.",
		},
		{
			name:  "missing sections and instructions left out",
			agent: &model.TutorAgent{Persona: "You are helpful.", ResponseStyle: "  "},
			ctx:   PromptContext{ClassName: "C", TaskTitle: "T"},
			want:  "Context\n" + `You are tutoring a student in the class "C" on the task "T".` + "\n\n## Persona\nYou are helpful.",
		},
		{
			name:  "placeholders filled in the sections only",
			agent: &model.TutorAgent{Persona: "Call the student {student_name}. The class is {class_name}; the task is {task_title}: {task_instructions} {unknown}"},
			ctx:   PromptContext{ClassName: "Bio", TaskTitle: "Cells", TaskInstructions: strp("Use {student_name}."), StudentName: "Bima"},
			want: "Context\n" + `You are tutoring a student in the class "Bio" on the task "Cells". Task instructions: Use {student_name}.` +
				"\n\n## Persona\nCall the student Bima. The class is Bio; the task is Cells: Use {student_name}. {unknown}",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := AssemblePrompt(c.agent, c.ctx); got != c.want {
				t.Fatalf("prompt:\n got  %q\n want %q", got, c.want)
			}
		})
	}
}
