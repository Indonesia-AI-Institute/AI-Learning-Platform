package handler

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// CatalogHandler is the admin classes screens (Go only, admin only; see
// the access map in routes.go): class cards, and a class's tasks,
// materials, students, chats and invitation code.
//
// It also serves the teacher's Classes page (T-1..T-4): every school
// class, a copy of any class (D-018), and the invitation code of a class
// the teacher owns.
type CatalogHandler struct {
	svc       *service.AdminCatalogService
	materials *service.MaterialService
	copies    *service.ClassCopyService
}

func NewCatalogHandler(svc *service.AdminCatalogService, materials *service.MaterialService,
	copies *service.ClassCopyService) *CatalogHandler {
	return &CatalogHandler{svc: svc, materials: materials, copies: copies}
}

func taskResponse(r *repository.AdminTaskRow) model.AdminTaskResponse {
	return model.AdminTaskResponse{ID: r.ID, ClassID: r.ClassID, Title: r.Title, Description: r.Description,
		DueDate: utils.PyTimePtr(r.DueDate), AgentID: r.AgentID, AgentName: r.AgentName, ChatsCount: r.ChatsCount,
		CreatedAt: utils.PyTime{Time: r.CreatedAt}}
}

func materialResponse(r *repository.MaterialRow) model.MaterialResponse {
	return model.MaterialResponse{ID: r.ID, ClassID: r.ClassID, FileName: r.FileName, FileType: r.FileType,
		SizeBytes: r.SizeBytes, AddedBy: r.UploadedBy, AddedByName: r.UploaderName,
		CreatedAt: utils.PyTime{Time: r.CreatedAt}}
}

func classResponse(r *repository.ClassRow, now time.Time) model.AdminClassResponse {
	owner := model.TeacherInfo{ID: r.OwnerID}
	if r.OwnerName != nil {
		owner.FullName = *r.OwnerName
	}
	return model.AdminClassResponse{
		ID: r.ID, Code: model.ClassCode(r.Number), Name: r.Name, Description: r.Description,
		State:     model.ClassState(r.StartDate, r.EndDate, now),
		StartDate: model.FormatDate(r.StartDate), EndDate: model.FormatDate(r.EndDate),
		Owner: owner, TaskCount: r.TaskCount, StudentCount: r.StudentCount, MaterialCount: r.MaterialCount,
		CreatedAt: utils.PyTimePtr(r.CreatedAt),
	}
}

// notFoundOr400 maps a missing row to 404 and any other refused value
// (a teacher that is not active, an end before the start) to 400.
func notFoundOr400(err error) error {
	if ve, ok := service.IsValueError(err); ok {
		switch ve.Msg {
		case "Class not found.", "Task not found.", "Material not found.":
			return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
		}
	}
	return serviceError(err, http.StatusBadRequest)
}

func chatResponse(r *repository.ClassChatRow) model.ClassChatResponse {
	return model.ClassChatResponse{StudentID: r.StudentID, StudentName: r.StudentName, IDNumber: r.IDNumber,
		TaskID: r.TaskID, TaskTitle: r.TaskTitle, Sessions: r.Sessions, Prompts: r.Prompts, LastAt: utils.PyTimePtr(r.LastAt)}
}

// ---- tasks

func (h *CatalogHandler) ListTasks(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.Tasks(c.Request().Context(), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := make([]model.AdminTaskResponse, len(rows))
	for i := range rows {
		out[i] = taskResponse(&rows[i])
	}
	return c.JSON(http.StatusOK, out)
}

func (h *CatalogHandler) CreateTask(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	in := parseTaskCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	row, err := h.svc.CreateTask(c.Request().Context(), middleware.CurrentUser(c), classID, in)
	if err != nil {
		return taskError(err)
	}
	return c.JSON(http.StatusCreated, taskResponse(row))
}

func (h *CatalogHandler) UpdateTask(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	fields := parseTaskUpdate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	row, err := h.svc.UpdateTask(c.Request().Context(), middleware.CurrentUser(c), id, fields)
	if err != nil {
		return taskError(err)
	}
	return c.JSON(http.StatusOK, taskResponse(row))
}

func (h *CatalogHandler) DeleteTask(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.DeleteTask(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

// ---- materials

func (h *CatalogHandler) ListMaterials(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.materials.List(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := make([]model.MaterialResponse, len(rows))
	for i := range rows {
		out[i] = materialResponse(&rows[i])
	}
	return c.JSON(http.StatusOK, out)
}

// UploadMaterial takes one file as multipart/form-data, field "file".
func (h *CatalogHandler) UploadMaterial(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	req := c.Request()
	// Room for the multipart framing around a file at the size limit.
	req.Body = http.MaxBytesReader(c.Response(), req.Body, service.MaxMaterialSize+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgMaterialTooBig)
		}
		errs.Add("missing", []any{"body", "file"}, "Field required", nil, nil)
		return errs.Err()
	}
	if fh.Size > service.MaxMaterialSize {
		return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgMaterialTooBig)
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	row, err := h.materials.Upload(req.Context(), middleware.CurrentUser(c), classID, fh.Filename, fh.Size, f)
	if err != nil {
		if ve, ok := service.IsValueError(err); ok && ve.Msg == "Class not found." {
			return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
		}
		return serviceError(err, http.StatusUnprocessableEntity)
	}
	return c.JSON(http.StatusCreated, materialResponse(row))
}

func (h *CatalogHandler) DownloadMaterial(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "material_id")
	if err := errs.Err(); err != nil {
		return err
	}
	m, obj, err := h.materials.Open(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	defer obj.Body.Close()
	ct := m.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": m.FileName})
	if disposition == "" {
		disposition = fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(m.FileName))
	}
	hdr := c.Response().Header()
	hdr.Set(echo.HeaderContentDisposition, disposition)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set(echo.HeaderContentLength, strconv.FormatInt(obj.Size, 10))
	return c.Stream(http.StatusOK, ct, obj.Body)
}

func (h *CatalogHandler) DeleteMaterial(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "material_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.materials.Delete(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

// ---- classes

// ListClasses is the class cards, filtered by ?state=upcoming|active|ended
// and a search ?q= over name, code and owner.
func (h *CatalogHandler) ListClasses(c echo.Context) error {
	var errs utils.Errors
	state := queryEnum(c, &errs, "state", model.ClassUpcoming, model.ClassActive, model.ClassEnded)
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.Classes(c.Request().Context(), state, c.QueryParam("q"))
	if err != nil {
		return err
	}
	now := h.svc.Now()
	out := make([]model.AdminClassResponse, len(rows))
	for i := range rows {
		out[i] = classResponse(&rows[i], now)
	}
	return c.JSON(http.StatusOK, out)
}

func (h *CatalogHandler) GetClass(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	row, err := h.svc.Class(c.Request().Context(), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, classResponse(row, h.svc.Now()))
}

func (h *CatalogHandler) CreateClass(c echo.Context) error {
	var errs utils.Errors
	in := parseClass(&errs, middleware.Body(c), true)
	if err := errs.Err(); err != nil {
		return err
	}
	row, err := h.svc.CreateClass(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, classResponse(row, h.svc.Now()))
}

func (h *CatalogHandler) UpdateClass(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	in := parseClass(&errs, middleware.Body(c), true)
	if err := errs.Err(); err != nil {
		return err
	}
	row, err := h.svc.UpdateClass(c.Request().Context(), middleware.CurrentUser(c), id, in)
	if err != nil {
		return notFoundOr400(err)
	}
	return c.JSON(http.StatusOK, classResponse(row, h.svc.Now()))
}

func (h *CatalogHandler) DeleteClass(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.DeleteClass(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *CatalogHandler) InviteCode(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	renew := parseInviteRenew(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	code, expires, err := h.svc.InviteCode(c.Request().Context(), id, renew)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.InviteCodeResponse{Code: code, ExpiresAt: utils.PyTime{Time: expires}})
}

// SchoolClasses is GET /classes/school: every class as a card, with
// whether the viewer manages it.
func (h *CatalogHandler) SchoolClasses(c echo.Context) error {
	var errs utils.Errors
	state := queryEnum(c, &errs, "state", model.ClassUpcoming, model.ClassActive, model.ClassEnded)
	if err := errs.Err(); err != nil {
		return err
	}
	user := middleware.CurrentUser(c)
	rows, err := h.svc.SchoolClasses(c.Request().Context(), user, state, c.QueryParam("q"))
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	now := h.svc.Now()
	out := make([]model.SchoolClassResponse, len(rows))
	for i := range rows {
		out[i] = model.SchoolClassResponse{AdminClassResponse: classResponse(&rows[i], now),
			Mine: user.IsAdmin() || rows[i].OwnerID == user.ID}
	}
	return c.JSON(http.StatusOK, out)
}

// CopyClass is POST /classes/:class_id/copy (PRD p.6, TS-2, AS-5): 201
// with the new class as a card.
func (h *CatalogHandler) CopyClass(c echo.Context) error {
	var errs utils.Errors
	user := middleware.CurrentUser(c)
	id := pathUUID(c, &errs, "class_id")
	in := parseClassCopy(&errs, middleware.Body(c), user.IsAdmin())
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.copies.Copy(c.Request().Context(), user, id, in)
	if err != nil {
		return notFoundOr400(err)
	}
	row, err := h.svc.Class(c.Request().Context(), class.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, classResponse(row, h.svc.Now()))
}

// OwnInviteCode is POST /classes/:class_id/invite-code: the code of a class
// the user manages (PRD T-2, TS-3).
func (h *CatalogHandler) OwnInviteCode(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	renew := parseInviteRenew(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	code, expires, err := h.svc.OwnInviteCode(c.Request().Context(), middleware.CurrentUser(c), id, renew)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.InviteCodeResponse{Code: code, ExpiresAt: utils.PyTime{Time: expires}})
}

func (h *CatalogHandler) ListStudents(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.Students(c.Request().Context(), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := make([]model.ClassStudentResponse, len(rows))
	for i, r := range rows {
		out[i] = model.ClassStudentResponse{StudentID: r.StudentID, FullName: r.FullName, Email: r.Email,
			IDNumber: r.IDNumber, Status: r.Status.APIValue(), EnrolledAt: utils.PyTimePtr(r.EnrolledAt), ChatsCount: r.ChatsCount,
			LiteracyScore: r.LiteracyScore, LiteracyGrading: r.LiteracyGrading}
	}
	return c.JSON(http.StatusOK, out)
}

func (h *CatalogHandler) RemoveStudent(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	studentID := pathUUID(c, &errs, "student_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.RemoveStudent(c.Request().Context(), classID, studentID); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *CatalogHandler) ListChats(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.Chats(c.Request().Context(), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := make([]model.ClassChatResponse, len(rows))
	for i := range rows {
		out[i] = chatResponse(&rows[i])
	}
	return c.JSON(http.StatusOK, out)
}

func (h *CatalogHandler) ChatTranscript(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	studentID := pathUUID(c, &errs, "student_id")
	taskID := pathUUID(c, &errs, "task_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	row, msgs, err := h.svc.Transcript(ctx, classID, studentID, taskID)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	class, err := h.svc.Class(ctx, classID)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := model.ClassChatTranscriptResponse{Chat: chatResponse(row), ClassName: class.Name,
		Messages: make([]model.TranscriptMessageResponse, len(msgs))}
	for i, m := range msgs {
		out.Messages[i] = model.TranscriptMessageResponse{SessionID: m.SessionID, Role: m.Role.APIValue(),
			Content: m.Content, CreatedAt: utils.PyTime{Time: m.CreatedAt},
			Interrupted: m.Role == model.MessageRoleAssistant && m.Status != model.MessageCompleted}
	}
	return c.JSON(http.StatusOK, out)
}
