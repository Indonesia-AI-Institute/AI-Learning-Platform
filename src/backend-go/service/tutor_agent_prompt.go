package service

import (
	"strings"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// PromptContext is what the platform knows about a chat and adds to every
// tutor prompt, so an agent's author never has to write it.
type PromptContext struct {
	CourseName       string
	TaskTitle        string
	TaskInstructions *string
	StudentName      string
}

// promptSections are an agent's sections in prompt order, with the
// headings the admin screen uses.
var promptSections = []struct {
	heading string
	text    func(*model.TutorAgent) string
}{
	{"Persona", func(a *model.TutorAgent) string { return a.Persona }},
	{"Teaching approach", func(a *model.TutorAgent) string { return a.Approach }},
	{"Guardrails", func(a *model.TutorAgent) string { return a.Guardrails }},
	{"Response style", func(a *model.TutorAgent) string { return a.ResponseStyle }},
}

// AssemblePrompt is the system prompt a task's tutor receives: the context
// paragraph, then each non-empty section under its heading. The admin
// screen's "Preview the full prompt" renders the same shape.
//
// Placeholders in the sections ({course_name}, {task_title},
// {task_instructions}, {student_name}) are filled in a single pass, so text
// substituted in is never itself expanded.
func AssemblePrompt(a *model.TutorAgent, pc PromptContext) string {
	instructions := ""
	if pc.TaskInstructions != nil {
		instructions = strings.TrimSpace(*pc.TaskInstructions)
	}
	fill := strings.NewReplacer(
		"{course_name}", pc.CourseName,
		"{task_title}", pc.TaskTitle,
		"{task_instructions}", instructions,
		"{student_name}", pc.StudentName,
	)

	var b strings.Builder
	b.WriteString("Context\nYou are tutoring a student in the course \"" + pc.CourseName +
		"\" on the task \"" + pc.TaskTitle + "\".")
	if instructions != "" {
		b.WriteString(" Task instructions: " + instructions)
	}
	for _, s := range promptSections {
		text := strings.TrimSpace(s.text(a))
		if text == "" {
			continue
		}
		b.WriteString("\n\n## " + s.heading + "\n" + fill.Replace(text))
	}
	return b.String()
}
