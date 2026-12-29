package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// TaskImageHandler is the images in task instructions (D-009): the
// editor uploads them, every reader of the task loads them.
type TaskImageHandler struct{ svc *service.TaskImageService }

func NewTaskImageHandler(svc *service.TaskImageService) *TaskImageHandler {
	return &TaskImageHandler{svc: svc}
}

// TaskImageResponse is an uploaded image; url is what the instructions'
// <img src> holds.
type TaskImageResponse struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// Upload takes one image as multipart/form-data, field "file".
func (h *TaskImageHandler) Upload(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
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
	img, err := h.svc.Upload(req.Context(), middleware.CurrentUser(c), classID, fh.Size, f)
	if err != nil {
		if ve, ok := service.IsValueError(err); ok && ve.Msg == "Class not found." {
			return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
		}
		return serviceError(err, http.StatusUnprocessableEntity)
	}
	return c.JSON(http.StatusCreated, TaskImageResponse{ID: img.ID.String(), URL: service.ImageURL(img.ID)})
}

// Get streams an image to anyone who may read its class's tasks. An image
// never changes (a new one gets a new id), so the browser may keep it.
func (h *TaskImageHandler) Get(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "image_id")
	if err := errs.Err(); err != nil {
		return err
	}
	img, obj, err := h.svc.Open(c.Request().Context(), middleware.CurrentUser(c), id)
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
