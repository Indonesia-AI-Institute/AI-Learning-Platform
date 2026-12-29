package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// LiteracyBankHandler is the admin's question bank and its images (A-7,
// D-026), and the teacher list of the Graders tab (A-8).
type LiteracyBankHandler struct{ svc *service.LiteracyBankService }

func NewLiteracyBankHandler(svc *service.LiteracyBankService) *LiteracyBankHandler {
	return &LiteracyBankHandler{svc: svc}
}

// bankError: what the admin wrote is refused with 422; a missing question
// or image is 404.
func bankError(err error) error {
	if ve, ok := service.IsValueError(err); ok && service.IsQuestionInputError(ve.Msg) {
		return utils.NewHTTPError(http.StatusUnprocessableEntity, ve.Msg)
	}
	return serviceError(err, http.StatusNotFound)
}

func questionSummary(q *model.LiteracyQuestion, images int) model.LiteracyQuestionSummary {
	return model.LiteracyQuestionSummary{ID: q.ID, Code: "Q-" + strconv.Itoa(q.Number), Title: q.Title, Type: q.Type,
		MaxScore: q.MaxScore, ImageCount: images, UpdatedAt: utils.PyTime{Time: q.UpdatedAt}}
}

func questionResponse(q *model.LiteracyQuestion) model.LiteracyQuestionResponse {
	out := model.LiteracyQuestionResponse{Prompt: q.Prompt, Options: []string{}, CorrectIndex: q.CorrectIndex, Rubric: q.Rubric}
	if q.Options != nil {
		_ = json.Unmarshal([]byte(*q.Options), &out.Options)
	}
	// The editor reads the images from the text; the count is for the list.
	out.LiteracyQuestionSummary = questionSummary(q, 0)
	return out
}

func (h *LiteracyBankHandler) List(c echo.Context) error {
	var errs utils.Errors
	skip := errs.QueryInt("skip", query(c, "skip"), utils.IntRule{Default: 0, Min: utils.Bound(0)})
	limit := errs.QueryInt("limit", query(c, "limit"), utils.IntRule{Default: 10, Min: utils.Bound(1), Max: utils.Bound(100)})
	f := repository.LiteracyQuestionFilter{Skip: skip, Limit: limit}
	if v := query(c, "q"); v != nil {
		f.Search = *v
	}
	if v := query(c, "type"); v != nil && *v != "" {
		if *v != model.LiteracyMCQ && *v != model.LiteracyEssay {
			errs.Add("enum", []any{"query", "type"}, "Input should be 'MCQ' or 'ESSAY'", *v,
				map[string]any{"expected": "'MCQ' or 'ESSAY'"})
		}
		f.Type = *v
	}
	if err := errs.Err(); err != nil {
		return err
	}
	bank, err := h.svc.List(c.Request().Context(), f)
	if err != nil {
		return err
	}
	out := model.LiteracyBankResponse{Total: bank.Total, Skip: skip, Limit: limit, MCQCount: bank.MCQCount,
		EssayCount: bank.EssayCount, Items: make([]model.LiteracyQuestionSummary, len(bank.Items))}
	for i := range bank.Items {
		out.Items[i] = questionSummary(&bank.Items[i].LiteracyQuestion, bank.Items[i].ImageCount)
	}
	return c.JSON(http.StatusOK, out)
}

func (h *LiteracyBankHandler) Get(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "question_id")
	if err := errs.Err(); err != nil {
		return err
	}
	q, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return bankError(err)
	}
	return c.JSON(http.StatusOK, questionResponse(q))
}

// bodyInt reads a whole number field; 3.5 or "4" is refused like a
// revised score (parseRevision), never rounded.
func bodyInt(errs *utils.Errors, obj map[string]any, name string, f utils.Field) *int {
	raw, ok := obj[name]
	loc := []any{"body", name}
	switch {
	case !ok && f.Optional:
		return nil
	case !ok:
		errs.Add("missing", loc, "Field required", obj, nil)
		return nil
	case raw == nil && f.Nullable:
		return nil
	}
	if n, isNum := raw.(json.Number); isNum {
		if i, err := strconv.Atoi(n.String()); err == nil {
			return &i
		}
	}
	errs.Add("int_type", loc, "Input should be a valid integer", raw, nil)
	return nil
}

// parseQuestion reads the editor's body. Field rules with the design's
// messages are the service's (checkQuestion); here only the types.
func parseQuestion(errs *utils.Errors, raw any) service.QuestionInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.QuestionInput{}
	}
	title, _ := errs.Str(obj, body, "title", utils.StrRule{Field: required, MaxLen: 500})
	typ, _ := errs.Enum(obj, body, "type", required, model.LiteracyMCQ, model.LiteracyEssay)
	prompt, _ := errs.Str(obj, body, "prompt", utils.StrRule{Field: required, MaxLen: service.MaxInstructionsLen})
	rubric, _ := errs.Str(obj, body, "rubric", utils.StrRule{Field: optionalNil, MaxLen: 10_000})
	correct := bodyInt(errs, obj, "correct_index", optionalNil)
	points := bodyInt(errs, obj, "max_score", required)
	var opts []string
	if items, ok := errs.List(obj, body, "options", optionalNil, 10); ok {
		for i, it := range items {
			s, isStr := it.(string)
			if !isStr {
				errs.Add("string_type", []any{"body", "options", i}, "Input should be a valid string", it, nil)
				continue
			}
			opts = append(opts, s)
		}
	}
	if errs.Len() > 0 {
		return service.QuestionInput{}
	}
	return service.QuestionInput{Title: *title, Type: *typ, Prompt: *prompt, Options: opts, CorrectIndex: correct,
		Rubric: rubric, MaxScore: *points}
}

func (h *LiteracyBankHandler) Create(c echo.Context) error {
	var errs utils.Errors
	in := parseQuestion(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	q, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return bankError(err)
	}
	return c.JSON(http.StatusCreated, questionResponse(q))
}

func (h *LiteracyBankHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "question_id")
	in := parseQuestion(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	q, err := h.svc.Update(c.Request().Context(), id, in)
	if err != nil {
		return bankError(err)
	}
	return c.JSON(http.StatusOK, questionResponse(q))
}

func (h *LiteracyBankHandler) Delete(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "question_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return bankError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

// UploadImage takes one image as multipart/form-data, field "file".
func (h *LiteracyBankHandler) UploadImage(c echo.Context) error {
	var errs utils.Errors
	req := c.Request()
	req.Body = http.MaxBytesReader(c.Response(), req.Body, service.MaxTaskImageSize+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgImageSize)
		}
		errs.Add("missing", []any{"body", "file"}, "Field required", nil, nil)
		return errs.Err()
	}
	if fh.Size > service.MaxTaskImageSize {
		return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgImageSize)
	}
	// The body limit is below what a form keeps in memory: this cannot fail.
	f, _ := fh.Open()
	defer f.Close()
	img, err := h.svc.UploadImage(req.Context(), middleware.CurrentUser(c), fh.Size, f)
	if err != nil {
		return bankError(err)
	}
	return c.JSON(http.StatusCreated, model.LiteracyImageResponse{ID: img.ID.String(), URL: service.LiteracyImageURL(img.ID)})
}

// Image streams a question image to any signed-in user. An image never
// changes (a new one gets a new id), so the browser may keep it.
func (h *LiteracyBankHandler) Image(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "image_id")
	if err := errs.Err(); err != nil {
		return err
	}
	img, obj, err := h.svc.OpenImage(c.Request().Context(), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	defer obj.Body.Close()
	hdr := c.Response().Header()
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", "private, max-age=86400, immutable")
	hdr.Set(echo.HeaderContentLength, strconv.FormatInt(obj.Size, 10))
	return c.Stream(http.StatusOK, img.ContentType, obj.Body)
}

// Teachers is every active teacher for the Graders tab.
func (h *LiteracyBankHandler) Teachers(c echo.Context) error {
	rows, err := h.svc.Teachers(c.Request().Context())
	if err != nil {
		return err
	}
	out := make([]model.LiteracyTeacherResponse, len(rows))
	for i, r := range rows {
		out[i] = model.LiteracyTeacherResponse{UserID: r.ID, FullName: r.FullName, Email: r.Email, Classes: r.Classes,
			Revisions: r.Revisions, IsGrader: r.IsGrader}
	}
	return c.JSON(http.StatusOK, out)
}
