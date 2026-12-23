package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

const (
	msgCopyRole   = "Only teachers can copy classes."
	msgCopyFailed = "The class could not be copied. Try again."
)

// CopyInput is the new class a copy makes (PRD p.6): a name and new dates,
// and for an admin the teacher who owns it. KeepDescription takes the
// source's description instead of Description.
type CopyInput struct {
	ClassInput
	KeepDescription bool
}

// ClassCopyService copies a class (PRD p.6 "Copying a class", TS-2, AS-5,
// decision D-018). A teacher copies any school class to themselves; an
// admin copies any class to an active teacher. The copy has the source's
// description, tasks (due dates cleared, created now), the images in their
// instructions, the class's files and the tasks' tutor agent links; never
// its students, invitation code, chats or ICAP results. The source is only
// read.
type ClassCopyService struct {
	classes *ClassService
	copies  repository.ClassCopyRepository
	store   storage.Store
	now     func() time.Time
}

func NewClassCopyService(classes *ClassService, copies repository.ClassCopyRepository, store storage.Store) *ClassCopyService {
	return &ClassCopyService{classes: classes, copies: copies, store: store, now: utils.Now}
}

// objectCopy is one stored file the copy duplicates.
type objectCopy struct{ src, dst string }

// Copy makes the new class. Objects are copied first, then every row is
// inserted in one transaction; if either fails, the objects already copied
// are removed (repo rule 9), so a failed copy leaves nothing behind.
func (s *ClassCopyService) Copy(ctx context.Context, user *model.User, sourceID uuid.UUID, in CopyInput) (*model.Class, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr(msgCopyRole)
	}
	src, err := s.classes.classes.Get(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return nil, valueErr(msgNoClass)
	}
	owner, err := s.classes.owner(ctx, user, in.OwnerID)
	if err != nil {
		return nil, err
	}
	if in.KeepDescription {
		in.Description = src.Description
	}
	if err := s.classes.check(ctx, user, owner, in.ClassInput, nil); err != nil {
		return nil, err
	}
	source, err := s.copies.Source(ctx, src.ID, owner)
	if err != nil {
		return nil, err
	}

	now := s.now()
	plan := planCopy(source, owner, user.ID, now)
	plan.Class = &model.Class{
		ID: uuid.New(), OwnerID: owner, Name: in.Name, Description: in.Description,
		StartDate: model.DateOnly(in.StartDate), EndDate: model.DateOnly(in.EndDate), CreatedAt: &now,
	}
	objects := plan.place(plan.Class.ID)

	copied := make([]string, 0, len(objects))
	for _, o := range objects {
		if err := s.store.Copy(ctx, o.src, o.dst); err != nil {
			log.Error().Err(err).Str("src", o.src).Str("dst", o.dst).Msg("class copy: object copy failed")
			s.remove(ctx, copied)
			return nil, unavailableErr(msgCopyFailed)
		}
		copied = append(copied, o.dst)
	}
	if err := s.copies.Insert(ctx, plan.ClassCopy); err != nil {
		s.remove(ctx, copied)
		return nil, err
	}
	s.classes.Emit(ctx, events.Event{Name: events.ClassCopied, ClassID: events.ID(plan.Class.ID),
		Properties: events.Props{"by_role": user.Role.APIValue(), "source_class_id": sourceID.String()}})
	return plan.Class, nil
}

// remove deletes objects a failed copy made; a failure is only logged,
// the caller already has an error to report.
func (s *ClassCopyService) remove(ctx context.Context, keys []string) {
	for _, k := range keys {
		if err := s.store.Delete(ctx, k); err != nil {
			log.Error().Err(err).Str("key", k).Msg("class copy: cleanup failed")
		}
	}
}

// copyPlan is a ClassCopy whose rows have new ids but no class yet.
type copyPlan struct {
	*repository.ClassCopy
	imageSrc    map[uuid.UUID]string // new image id -> source object key
	materialSrc map[uuid.UUID]string // new material id -> source object key
}

// planCopy gives every copied row a new id. Agents: a task keeps a shared
// agent or one the new owner already owns; any other agent (a Private
// agent of the source owner, TS-2) is copied once as a Private agent of
// the new owner, under a name free among the new owner's agents (" (2)"
// ..., D-043 Q-e), and every task that used it links that copy.
// Instructions get the new image ids; nothing else in them changes, so
// they stay as clean as CleanInstructions left them. The files are added
// to the new class by the person copying (by), now.
func planCopy(src *repository.CopySource, owner, by uuid.UUID, now time.Time) *copyPlan {
	p := &copyPlan{ClassCopy: &repository.ClassCopy{}, imageSrc: map[uuid.UUID]string{}, materialSrc: map[uuid.UUID]string{}}

	agentFor := map[uuid.UUID]uuid.UUID{}
	taken := map[string]bool{}
	for k := range src.OwnerNames {
		taken[k] = true
	}
	for _, t := range src.Tasks {
		if _, done := agentFor[t.AgentID]; done {
			continue
		}
		a, ok := src.Agents[t.AgentID]
		if !ok || a.IsShared || (a.OwnerID != nil && *a.OwnerID == owner) {
			agentFor[t.AgentID] = t.AgentID
			continue
		}
		name := model.UniqueAgentName(a.Name, taken)
		taken[model.AgentNameKey(name)] = true
		cp := model.TutorAgent{
			ID: uuid.New(), Name: name, Description: a.Description, Persona: a.Persona, Approach: a.Approach,
			Guardrails: a.Guardrails, ResponseStyle: a.ResponseStyle, OwnerID: &owner,
			WebSearch: a.WebSearch, WebFetch: a.WebFetch,
			IsShared: false, IsDefault: false, CreatedAt: now, UpdatedAt: now,
		}
		p.Agents = append(p.Agents, cp)
		agentFor[t.AgentID] = cp.ID
	}

	taskFor := map[uuid.UUID]uuid.UUID{}
	for _, t := range src.Tasks {
		taskFor[t.ID] = uuid.New()
	}
	imageFor := map[uuid.UUID]uuid.UUID{}
	for _, img := range src.Images {
		newTask, ok := taskFor[*img.TaskID]
		if !ok {
			continue
		}
		id := uuid.New()
		imageFor[img.ID] = id
		p.imageSrc[id] = img.ObjectKey
		p.Images = append(p.Images, model.TaskImage{
			ID: id, TaskID: &newTask, ContentType: img.ContentType, SizeBytes: img.SizeBytes,
			UploadedBy: img.UploadedBy, CreatedAt: now, UpdatedAt: now,
		})
	}

	// Created now, a microsecond apart in the source's order, so "newest
	// first" lists the copy as it listed the source.
	for i, t := range src.Tasks {
		at := now.Add(time.Duration(i) * time.Microsecond)
		p.Tasks = append(p.Tasks, model.Task{
			ID: taskFor[t.ID], Title: t.Title, Description: rewriteImages(t.Description, imageFor),
			DueDate: nil, IsActive: t.IsActive, AgentID: agentFor[t.AgentID], CreatedAt: at, UpdatedAt: at,
		})
	}

	for _, m := range src.Materials {
		id := uuid.New()
		p.materialSrc[id] = m.ObjectKey
		p.Materials = append(p.Materials, model.ClassMaterial{
			ID: id, FileName: m.FileName, FileType: m.FileType, SizeBytes: m.SizeBytes,
			ContentType: m.ContentType, UploadedBy: &by, CreatedAt: now, UpdatedAt: now,
		})
	}
	return p
}

// place puts the rows in the new class, gives files their own keys under
// it, and lists the objects to copy.
func (p *copyPlan) place(classID uuid.UUID) []objectCopy {
	var objects []objectCopy
	for i := range p.Tasks {
		p.Tasks[i].ClassID = classID
	}
	for i := range p.Images {
		img := &p.Images[i]
		img.ClassID = classID
		img.ObjectKey = taskImageKey(classID, img.ID)
		objects = append(objects, objectCopy{src: p.imageSrc[img.ID], dst: img.ObjectKey})
	}
	for i := range p.Materials {
		m := &p.Materials[i]
		m.ClassID = classID
		m.ObjectKey = materialKey(classID, m.ID)
		objects = append(objects, objectCopy{src: p.materialSrc[m.ID], dst: m.ObjectKey})
	}
	return objects
}

// rewriteImages swaps each /task-images/<old id> for the copy's id.
func rewriteImages(html *string, ids map[uuid.UUID]uuid.UUID) *string {
	if html == nil {
		return nil
	}
	out := imageSrcAnywhere.ReplaceAllStringFunc(*html, func(m string) string {
		old, err := uuid.Parse(m[len("/task-images/"):])
		if err != nil {
			return m
		}
		if id, ok := ids[old]; ok {
			return ImageURL(id)
		}
		return m
	})
	return &out
}
