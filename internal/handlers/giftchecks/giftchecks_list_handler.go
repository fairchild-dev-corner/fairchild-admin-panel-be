package handlers

import (
	"net/http"

	cc "fairchild-admin-panel-be/internal/constants"
	middlewares "fairchild-admin-panel-be/internal/middlewares"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	"fairchild-admin-panel-be/internal/utils"
	loggers "fairchild-admin-panel-be/internal/utils/loggers"

	"github.com/gin-gonic/gin"
)

// handleListSummary: GET /admin/gift-checks/list
func (h *GiftChecksHandler) handleListSummary(ctx *gin.Context) {
	s, err := h.service.ListSummary(ctx)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleListCheck: POST /admin/gift-checks/list/check (multipart, field
// "file") - reads the GC list file and reports who is on it and what saving
// it would change. Nothing is saved.
func (h *GiftChecksHandler) handleListCheck(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, models.MaxListBytes+(1<<20))
	header, err := ctx.FormFile("file")
	if err != nil {
		loggers.GetCommonError(ctx, cc.MASTER_LIST_NO_FILE, http.StatusBadRequest)
		return
	}
	file, err := header.Open()
	if err != nil {
		loggers.GetCommonError(ctx, cc.MASTER_LIST_NO_FILE, http.StatusBadRequest)
		return
	}
	defer file.Close()

	check, err := h.service.CheckList(ctx, header.Filename, file)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, check)
}

// handleListSave: PUT /admin/gift-checks/list {fileName, members} - replaces
// the GC list with the confirmed members.
func (h *GiftChecksHandler) handleListSave(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SaveListRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.service.SaveList(ctx, &req, actor)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleRFIDSummary: GET /admin/gift-checks/rfid
func (h *GiftChecksHandler) handleRFIDSummary(ctx *gin.Context) {
	s, err := h.service.RFIDSummary(ctx)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleRFIDCheck: POST /admin/gift-checks/rfid/check (multipart, field
// "file") - reads the RFID card file and reports what's on it. Nothing is saved.
func (h *GiftChecksHandler) handleRFIDCheck(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, models.MaxRFIDBytes+(1<<20))
	header, err := ctx.FormFile("file")
	if err != nil {
		loggers.GetCommonError(ctx, cc.MASTER_LIST_NO_FILE, http.StatusBadRequest)
		return
	}
	file, err := header.Open()
	if err != nil {
		loggers.GetCommonError(ctx, cc.MASTER_LIST_NO_FILE, http.StatusBadRequest)
		return
	}
	defer file.Close()

	check, err := h.service.CheckRFID(ctx, header.Filename, file)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, check)
}

// handleRFIDSave: PUT /admin/gift-checks/rfid {fileName, cards} - replaces the
// RFID card list with the confirmed cards.
func (h *GiftChecksHandler) handleRFIDSave(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SaveRFIDRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.service.SaveRFID(ctx, &req, actor)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleListClear: POST /admin/gift-checks/list/clear {password} - empties the
// GC list so nobody can claim until a new one is uploaded. Needs the admin's
// own password.
func (h *GiftChecksHandler) handleListClear(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.ResetRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.service.ClearList(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}
