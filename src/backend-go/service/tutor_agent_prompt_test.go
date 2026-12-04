package service

import (
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func strp(s string) *string { return &s }

// The prompt is what the admin screen's "Preview the full prompt" shows: a
// context paragraph the platform adds, then each section under its heading.
func TestAssemblePromptFullAgent(t *testing.T) {
	a := &model.TutorAgent{
		Persona:       "You are a patient tutor.",
		Approach:      "Ask one guiding question at a time.",
		Guardrails:    "Never write the assignment.",
		ResponseStyle: "At most four sentences.",
	}
	got := AssemblePrompt(a, PromptContext{
		CourseName: "Physics 11", TaskTitle: "Newton's laws", TaskInstructions: strp("Explain the second law."), StudentName: "Alya",
	})
	want := "Context\n" +
		`You are tutoring a student in the course "Physics 11" on the task "Newton's laws". ` +
		"Task instructions: Explain the second law." +
		"\n\n## Persona\nYou are a patient tutor." +
		"\n\n## Teaching approach\nAsk one guiding question at a time." +
		"\n\n## Guardrails\nNever write the assignment." +
		"\n\n## Response style\nAt most four sentences."
	if got != want {
		t.Fatalf("prompt:\n got  %q\n want %q", got, want)
	}
}

// Empty sections are left out rather than sent as "(empty)", and a task
// without instructions says nothing about them.
func TestAssemblePromptSkipsWhatIsMissing(t *testing.T) {
	a := &model.TutorAgent{Persona: "You are helpful.", ResponseStyle: "  "}
	got := AssemblePrompt(a, PromptContext{CourseName: "C", TaskTitle: "T"})
	want := "Context\n" + `You are tutoring a student in the course "C" on the task "T".` + "\n\n## Persona\nYou are helpful."
	if got != want {
		t.Fatalf("prompt:\n got  %q\n want %q", got, want)
	}
}

// Placeholders an admin writes into a section are filled in. Substitution
// is one pass over the sections only, so a task description that happens
// to contain "{student_name}" is passed through as the teacher wrote it.
func TestAssemblePromptFillsPlaceholders(t *testing.T) {
	a := &model.TutorAgent{Persona: "Call the student {student_name}. The course is {course_name}; the task is {task_title}: {task_instructions} {unknown}"}
	got := AssemblePrompt(a, PromptContext{CourseName: "Bio", TaskTitle: "Cells", TaskInstructions: strp("Use {student_name}."), StudentName: "Bima"})
	want := "Context\n" + `You are tutoring a student in the course "Bio" on the task "Cells". Task instructions: Use {student_name}.` +
		"\n\n## Persona\nCall the student Bima. The course is Bio; the task is Cells: Use {student_name}. {unknown}"
	if got != want {
		t.Fatalf("prompt:\n got  %q\n want %q", got, want)
	}
}
