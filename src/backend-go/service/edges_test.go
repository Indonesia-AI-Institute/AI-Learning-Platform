package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
)

// The smaller cases of the services that need no database, or one rule of
// a call that the other tests do not reach.

// stubbornHistory is a history whose writes can fail.
type stubbornHistory struct {
	memHistory
	appendErr error
	updateErr func(fields map[string]any) error
}

func (h *stubbornHistory) AppendContent(ctx context.Context, id uuid.UUID, text string) error {
	if h.appendErr != nil {
		return h.appendErr
	}
	return h.memHistory.AppendContent(ctx, id, text)
}

func (h *stubbornHistory) Update(ctx context.Context, id uuid.UUID, f map[string]any) error {
	if h.updateErr != nil {
		if err := h.updateErr(f); err != nil {
			return err
		}
	}
	return h.memHistory.Update(ctx, id, f)
}

// eventStream plays events, then ends with err (io.EOF when nil).
type eventStream struct {
	events []llm.Event
	err    error
}

func (s *eventStream) Recv() (llm.Event, error) {
	if len(s.events) == 0 {
		if s.err != nil {
			return llm.Event{}, s.err
		}
		return llm.Event{}, io.EOF
	}
	ev := s.events[0]
	s.events = s.events[1:]
	return ev, nil
}

func (s *eventStream) Close() error { return nil }

// What a reply leaves behind when a write fails or the provider stops: the
// student sees an error only when the reply itself was not stored.
func TestReplyWrites(t *testing.T) {
	when := func(key string, value any) func(map[string]any) error {
		return func(f map[string]any) error {
			if v, ok := f[key]; ok && (value == nil || v == value) {
				return errDB
			}
			return nil
		}
	}
	start := llm.Event{Type: "start", Model: "m", Provider: "openai"}
	token := llm.Event{Type: "token", Content: "Hi"}
	reset := errors.New("connection reset")
	for _, c := range []struct {
		name    string
		history *stubbornHistory
		stream  *eventStream
		wantErr error
		event   string
		props   map[string]any
	}{
		{"stored", &stubbornHistory{}, &eventStream{events: []llm.Event{start, token}}, nil, events.TutorReplyCompleted, nil},
		{"a reply without text", &stubbornHistory{}, &eventStream{events: []llm.Event{start}}, nil, events.TutorReplyCompleted, nil},
		{"a partial write that fails is only logged", &stubbornHistory{appendErr: errDB}, &eventStream{events: []llm.Event{start, token}}, nil, events.TutorReplyCompleted, nil},
		{"the model's name cannot be stored", &stubbornHistory{updateErr: when("model_name", nil)}, &eventStream{events: []llm.Event{start, token}}, errDB,
			events.TutorReplyFailed, map[string]any{"error_code": events.ReplyProviderError, "provider_type": "openai"}},
		{"the finished reply cannot be stored", &stubbornHistory{updateErr: when("content", nil)}, &eventStream{events: []llm.Event{start, token}}, errDB, "", nil},
		{"the provider stops and the abort cannot be stored", &stubbornHistory{updateErr: when("status", model.MessageAborted)},
			&eventStream{events: []llm.Event{start, token}, err: reset}, reset,
			events.TutorReplyFailed, map[string]any{"error_code": events.ReplyProviderError, "provider_type": "openai"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{})
			rec := &recorder{t: t}
			conv := NewConversationService(w.sessionSvc, c.history, agent.NewRegistry(llm.NewServiceWithProvider(false, nil, w.prov)), nil, nil)
			conv.SetEvents(rec)
			c.history.add(w.chat.ID, model.MessageRoleAssistant, model.MessageStreaming, "")
			s := &SessionStream{c: conv, stream: c.stream, release: func() {}, assistantID: c.history.rows[0].ID, started: time.Now(),
				sess: w.chat, turn: &tutorTurn{}}
			if _, err := run(s); !errors.Is(err, c.wantErr) {
				t.Fatalf("got %v, want %v", err, c.wantErr)
			}
			want := []string{c.event}
			if c.event == "" {
				want = nil
			}
			if !equal(rec.names(), want) {
				t.Fatalf("events %v, want %v", rec.names(), want)
			}
			for k, v := range c.props {
				if got := rec.list[0].Properties[k]; got != v {
					t.Errorf("%s = %v, want %v", k, got, v)
				}
			}
		})
	}
}

// lateProvider accepts a stream, but only after the time limit.
type lateProvider struct {
	scriptProvider
	stream *scriptStream
}

func (p *lateProvider) OpenStream(ctx context.Context, _ []llm.Message, _ llm.Params) (llm.Stream, error) {
	<-ctx.Done()
	time.Sleep(5 * time.Millisecond)
	return p.stream, nil
}

// cancelingWeb is a web runner whose student leaves during the search.
type cancelingWeb struct {
	fakeWeb
	leave context.CancelFunc
}

func (w *cancelingWeb) Search(ctx context.Context, c web.SearchConfig, q string) ([]web.Result, error) {
	w.leave()
	return w.fakeWeb.Search(ctx, c, q)
}

// Why a reply does not start: no tutor, a student who left while the tutor
// searched, or a provider that accepts too late (its stream is closed).
func TestReplyDoesNotStart(t *testing.T) {
	late := &lateProvider{stream: &scriptStream{closed: make(chan struct{})}}
	for _, c := range []struct {
		name   string
		reg    *agent.Registry
		web    bool
		check  func(err error) bool
		status string
		event  []string
	}{
		{"no tutor", &agent.Registry{}, false, func(err error) bool { return err != nil }, "user:completed", nil},
		{"the student left", agent.NewRegistry(llm.NewServiceWithProvider(false, nil, &toolProvider{rounds: []roundReply{calls(search("a", "x"))}})), true,
			errIs(context.Canceled), "user:completed assistant:aborted", []string{events.TutorReplyStopped}},
		{"accepted too late", agent.NewRegistry(llm.NewServiceWithProvider(false, nil, late)), false,
			errIs(ErrTutorTimeout), "user:completed assistant:aborted", []string{events.TutorReplyFailed}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{})
			w.history.add(w.chat.ID, model.MessageRoleUser, model.MessageCompleted, "Q")
			ctx, leave := context.WithCancel(bg)
			defer leave()
			rec := &recorder{t: t}
			w.conv.agents = c.reg
			w.conv.SetEvents(rec)
			w.conv.SetWebTools(func(context.Context) (*WebTools, error) { return bothTools(), nil }, &cancelingWeb{leave: leave})
			var err error
			if ag, gerr := c.reg.Get(tutorAgent); gerr == nil {
				_, err = w.conv.reply(ctx, w.chat, &tutorTurn{ag: ag, web: webSwitch{search: c.web}})
			} else {
				_, err = w.conv.RetrySessionStream(ctx, w.student, w.chat.ID)
			}
			if !c.check(err) || w.roles() != c.status || !equal(rec.names(), c.event) {
				t.Fatalf("got %v, rows %q, events %v", err, w.roles(), rec.names())
			}
		})
	}
	select {
	case <-late.stream.closed:
	default:
		t.Fatal("the late stream was not closed")
	}
}

// PRD p.35 (D-031 Q-2): what the summary request holds and what comes of
// its answer.
func TestSummariseOldTurns(t *testing.T) {
	const turns = 8
	long := strings.Repeat("word ", 1600) // about 2,000 estimated tokens
	reply := func(text string) Summarizer {
		return func(context.Context, []llm.Message) (string, error) { return text, nil }
	}
	for _, c := range []struct {
		name      string
		summarize Summarizer
		saveFails bool
		stored    string // the summary so far, of the first two messages
		want      string
		asked     string
	}{
		{"no summarizer, the oldest are dropped", nil, false, "", "", ""},
		{"a new summary", reply("  New.  "), false, "", "New.", "Student: word"},
		{"added to the summary so far", reply("New."), false, "Old.", "New.", "Summary so far:\nOld.\n\nWhat followed:\nStudent: word"},
		{"an empty answer counts as a failure", reply("  "), false, "", "", ""},
		{"an answer that is too long is cut", reply(strings.Repeat("é", maxSummaryChars+5)), false, "", strings.Repeat("é", maxSummaryChars), ""},
		{"a summary that cannot be stored still serves this reply", reply("New."), true, "", "New.", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var steps []step
			if c.saveFails {
				steps = append(steps, x(`UPDATE "chat_sessions" SET "context_summary"`, 0).Fails(errDB))
			}
			w := dbtest.NewWorld(steps...)
			r := newRig(t, w.DB)
			var asked string
			if c.summarize != nil {
				r.chat.SetSummarizer(func(ctx context.Context, msgs []llm.Message) (string, error) {
					asked = msgs[1].Content
					return c.summarize(ctx, msgs)
				})
			}
			rows, msgs := make([]model.ChatHistory, turns), make([]llm.Message, turns)
			for i := range rows {
				rows[i] = model.ChatHistory{Role: model.MessageRoleUser, MessageIndex: ptr(i + 1)}
				msgs[i] = llm.Message{Role: "user", Content: long}
			}
			sess := &model.ChatSession{ID: idChat}
			if c.stored != "" {
				sess.ContextSummary, sess.ContextSummaryUntil = &c.stored, ptr(2)
			}
			got, from := r.chat.fitContext(bg, sess, rows, msgs)
			if got != c.want || from == 0 || !strings.HasPrefix(asked, c.asked) {
				t.Fatalf("summary %q from %d, asked %.60q", got, from, asked)
			}
			if c.want != "" && w.Sent(`UPDATE "chat_sessions" SET "context_summary"`) != 1 {
				t.Fatalf("sent %v", w.Log())
			}
		})
	}
}

// Small pieces of text the services build.
func TestServiceTexts(t *testing.T) {
	image := "/task-images/" + idImage.String()
	deep := strings.Repeat("<b>", 600) + "x" + strings.Repeat("</b>", 600)
	text := func(html string) string { s, _ := InstructionsText(html); return s }
	for _, c := range []struct{ name, got, want string }{
		{"a message that is only images", withImageNotes("", 2), "[Image] [Image]"},
		{"a message with an image", withImageNotes("Look", 1), "Look\n[Image]"},
		{"metadata of one key", pyJSONSpacing([]byte(`{"a":1}`)), `{"a": 1}`},
		{"metadata of two keys stays", pyJSONSpacing([]byte(`{"a":1,"b":2}`)), `{"a":1,"b":2}`},
		{"metadata that is no object stays", pyJSONSpacing([]byte(`[1]`)), `[1]`},
		{"text beside a paragraph", text(`<p>One</p>two<!-- note --><p>thr<!-- x -->ee</p>`), "One\n\ntwo\n\nthree"},
		{"white space between list items", text("<ul> <li>one</li> <li>two</li></ul>"), "- one\n- two"},
		{"white space between table rows", text("<table><tbody> <tr><td>a</td><td>b</td></tr> </tbody></table>"), "a | b"},
		{"tags nested past the parser's limit", text(deep), ""},
		{"a CSV error of another kind", csvProblem(io.ErrUnexpectedEOF), "The CSV could not be read."},
		{"a short value", shortly("student"), "student"},
		{"a long value", shortly(strings.Repeat("é", 33)), strings.Repeat("é", 32) + "…"},
		{"data of an unknown kind", roleDataMessage(&repository.RoleDataError{}), "The role cannot change: this user has data in a class."},
		{"a chat image's address", ChatImageURL(idImage), "/chat-images/" + idImage.String()},
		{"an image that was copied", *rewriteImages(ptr(`<img src="`+image+`">`), map[uuid.UUID]uuid.UUID{idImage: idOther}), `<img src="` + ImageURL(idOther) + `">`},
		{"an image that was not", *rewriteImages(ptr(`<img src="`+image+`">`), nil), `<img src="` + image + `">`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

// PRD p.36: a copy takes the images of the tasks it copies, no others.
func TestCopyLeavesStrayImages(t *testing.T) {
	for _, c := range []struct {
		name string
		task uuid.UUID
		want int
	}{{"of a copied task", idTask, 1}, {"of another task", idOther, 0}} {
		t.Run(c.name, func(t *testing.T) {
			p := planCopy(&repository.CopySource{Tasks: []model.Task{{ID: idTask, AgentID: idAgent}},
				Images: []model.TaskImage{{ID: idImage, TaskID: &c.task, ObjectKey: "k"}}}, idTeacher, idTeacher, clock)
			if len(p.imageSrc) != c.want {
				t.Fatalf("copies %d images, want %d", len(p.imageSrc), c.want)
			}
		})
	}
}

// The images of each message, as the web app loads them.
func TestImageURLs(t *testing.T) {
	for _, c := range []struct {
		name string
		in   map[uuid.UUID][]uuid.UUID
		want []string
	}{
		{"two images", map[uuid.UUID][]uuid.UUID{idMessage: {idImage, idOther}}, []string{ChatImageURL(idImage), ChatImageURL(idOther)}},
		{"none", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ImageURLs(c.in)[idMessage]; !equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

// PRD catalog: a task's events say whose agent it uses.
func TestTaskEventsNameTheAgentsVisibility(t *testing.T) {
	html := "<p>Write</p>"
	for _, c := range []struct {
		name  string
		agent row
		want  any
	}{
		{"shared", agentRow, "shared"},
		{"private", row{"id": idAgent, "owner_id": idTeacher, "is_shared": false}, "private"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, dbtest.NewWorld(school(q(agentByID, c.agent))...).DB)
			due := clock.Add(48 * time.Hour)
			if _, err := r.tasks.Create(bg, budi, idClass, TaskInput{Title: "Essay", Description: &html, DueDate: &due, AgentID: idAgent}); err != nil {
				t.Fatal(err)
			}
			if got := r.events.list[0].Properties["agent_visibility"]; got != c.want {
				t.Fatalf("visibility %v, want %v", got, c.want)
			}
		})
	}
}

// Rules the calls above reach only in one state of a row.
func TestRuleRefusals(t *testing.T) {
	attempt := func(status string, qType string) []step {
		return []step{q(attemptByID, plus(openAttempt, "status", status)), q(answersOf, plus(essayRow, "q_type", qType)),
			q(`FROM "literacy_answers" WHERE id`, plus(essayRow, "q_type", qType))}
	}
	revise := func(r *rig) error {
		return only(r.literacy.Revise(bg, admin, idAttempt, idAnswer, 8, "A better reading of it."))
	}
	restore := func(r *rig) error { return only(r.literacy.Restore(bg, admin, idAttempt, idAnswer)) }
	var manyIDs []row
	manyImages := ""
	for i := range byte(MaxQuestionImages + 1) {
		manyIDs = append(manyIDs, row{"id": uid(i + 1)})
		manyImages += `<img src="` + LiteracyImageURL(uid(i+1)) + `" alt="A leaf">`
	}
	bank := QuestionInput{Title: "Why", Type: model.LiteracyEssay, Prompt: " ", Rubric: ptr("Be fair."), MaxScore: 10}
	refuse(t, []refusal{
		{"revise a test that is not submitted", attempt(model.AttemptInProgress, model.LiteracyEssay), revise, valueIs(msgNoAttempt)},
		{"restore in a test that is not submitted", attempt(model.AttemptInProgress, model.LiteracyEssay), restore, valueIs(msgNoAttempt)},
		{"restore a choice question", attempt(model.AttemptSubmitted, model.LiteracyMCQ), restore, valueIs(MsgNotEssay)},
		{"a question without a text", []step{q(`FROM "literacy_questions" WHERE id = $1`, bankRow)},
			func(r *rig) error { return only(r.bank.Update(bg, idQuestion, bank)) }, valueIs(MsgNoQuestionText)},
		{"a question with too many images", []step{q(`SELECT "id" FROM "literacy_images"`, manyIDs...)}, func(r *rig) error {
			return only(r.bank.Create(bg, admin, QuestionInput{Title: "Why", Type: model.LiteracyEssay, Prompt: manyImages, Rubric: ptr("Be fair."), MaxScore: 10}))
		}, valueIs(MsgQuestionImages)},
		{"tasks of a class the student is not in", school(q(enrolment)), func(r *rig) error { return only(r.tasks.ListByClass(bg, ani, idClass, 0, 10)) },
			deniedIs("You are not enrolled in this class.")},
		{"another teacher's task", school(), func(r *rig) error { return only2(r.tasks.Owned(bg, someone, idTask)) }, deniedIs("You do not own this task.")},
		{"an image for an ended class", school(q(classByID, endedRow)), func(r *rig) error {
			return only(r.taskImages.Upload(bg, budi, idClass, int64(len(pngBytes)), reader(pngBytes)))
		}, isPermission},
		{"delete an agent that tasks use", []step{n(`FROM "tasks" WHERE agent_id = $1`, 2)}, func(r *rig) error { return r.agents.Delete(bg, idAgent) },
			conflictIs("This agent is used by 2 tasks. Give those tasks another agent first.")},
		{"a missing agent as the default", []step{x(`UPDATE "tutor_agents" SET`, 0)}, func(r *rig) error { return r.agents.MakeDefault(bg, idAgent) }, valueIs(msgNoAgent)},
		{"suspend a missing account", nil, func(r *rig) error { return only(r.users.Suspend(bg, admin, idStudent)) }, valueIs("User not found.")},
		{"no images to check", nil, func(r *rig) error { r.multimodal = false; return r.chatImages.Check(bg, idChat, nil) }, noErr},
		{"an import that is no CSV", nil, func(r *rig) error { return only(r.users.Import(bg, `full"name,email`)) },
			func(err error) bool {
				ve, ok := IsValueError(err)
				return ok && strings.HasPrefix(ve.Msg, "The CSV could not be read: ")
			}},
		{"an import with only bad rows", nil, func(r *rig) error {
			out, err := r.users.Import(bg, importHeader+"Budi,budi@school.sch.id\n")
			if err == nil && (out.Created != 0 || out.Skipped != 1) {
				t.Errorf("outcome %+v", out)
			}
			return err
		}, noErr},
	})
}

// PRD REV: the event says which level the teacher saw before.
func TestReviseSaysTheLevelBefore(t *testing.T) {
	for _, c := range []struct {
		name string
		chat row
		want any
	}{
		{"the level that counts", plus(plus(chatRow, "ai_level", model.ICAPPassive), "effective_level", model.ICAPActive), string(model.ICAPActive)},
		{"the AI's", plus(chatRow, "ai_level", model.ICAPPassive), string(model.ICAPPassive)},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, dbtest.NewWorld(q(`FROM chat_sessions s … WHERE s.id = $1`, row{"class_id": idClass, "owner_id": idTeacher}), q(chatByID, c.chat)).DB)
			if _, err := r.reviews.Revise(bg, budi, idChat, "Active", "They asked good questions."); err != nil {
				t.Fatal(err)
			}
			if got := r.events.list[0].Properties["from_level"]; got != c.want {
				t.Fatalf("from %v, want %v", got, c.want)
			}
		})
	}
}

// A transcript leaves out system messages.
func TestTranscriptLeavesOutSystem(t *testing.T) {
	for _, c := range []struct {
		name string
		role model.MessageRole
		want int
	}{{"student", model.MessageRoleUser, 1}, {"tutor", model.MessageRoleAssistant, 1}, {"system", model.MessageRoleSystem, 0}} {
		t.Run(c.name, func(t *testing.T) {
			lines, _ := transcriptLines([]model.ChatHistory{{Role: c.role, Content: "x", CreatedAt: clock}}, nil)
			if len(lines) != c.want {
				t.Fatalf("lines %q", lines)
			}
		})
	}
}
