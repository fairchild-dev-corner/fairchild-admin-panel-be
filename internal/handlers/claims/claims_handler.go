package handlers

import (
	"errors"
	caps "fairchild-admin-panel-be/internal/models/capabilities"
	"net/http"
	"strconv"

	cc "fairchild-admin-panel-be/internal/constants"
	middlewares "fairchild-admin-panel-be/internal/middlewares"
	models "fairchild-admin-panel-be/internal/models/claims"
	service "fairchild-admin-panel-be/internal/services/claims"
	"fairchild-admin-panel-be/internal/utils"
	loggers "fairchild-admin-panel-be/internal/utils/loggers"

	"github.com/gin-gonic/gin"
)

const (
	defaultPageSize = 15
	maxPageSize     = 100
)

type ClaimsHandler struct {
	claimsService *service.ClaimsService
}

func NewHandler(claimsService *service.ClaimsService) *ClaimsHandler {
	return &ClaimsHandler{claimsService: claimsService}
}

// RegisterRoutes mounts onto the already-guarded /admin group. Approving
// (which changes a portal account's email/mobile), rejecting or deleting a
// claim is one capability, admins only unless allowed for staff on the
// Capabilities page.
func (h *ClaimsHandler) RegisterRoutes(admin *gin.RouterGroup) {
	need := middlewares.RequireCapability
	admin.GET("/account-claims", need(caps.ClaimsView), h.handleList)
	admin.GET("/account-claims/export", need(caps.ClaimsView), h.handleExport)
	admin.GET("/account-claims/:id", need(caps.ClaimsView), h.handleGet)
	admin.GET("/account-claims/:id/photos/:kind", need(caps.ClaimsView), h.handlePhoto)
	admin.PUT("/account-claims/:id/approve", need(caps.ClaimsReview), h.handleApprove)
	admin.PUT("/account-claims/:id/reject", need(caps.ClaimsReview), h.handleReject)
	admin.DELETE("/account-claims/:id", need(caps.ClaimsReview), h.handleDelete)
}

// handleList: GET /admin/account-claims?status=&q=&month=&year=&page=&pageSize=
// month (YYYY-MM) or year (YYYY), in Asia/Manila, limits the submission
// date; without either, every date.
func (h *ClaimsHandler) handleList(ctx *gin.Context) {
	q := models.ClaimListQuery{
		Status:   ctx.DefaultQuery("status", cc.APPLICATION_STATUS_PENDING),
		Search:   ctx.Query("q"),
		Page:     max(1, atoiOr(ctx.Query("page"), 1)),
		PageSize: min(max(1, atoiOr(ctx.Query("pageSize"), defaultPageSize)), maxPageSize),
	}
	from, to, ok := utils.ParsePeriod(ctx.Query("month"), ctx.Query("year"))
	if !ok || !utils.IsTabFilter(models.Statuses, q.Status) {
		loggers.GetCommonError(ctx, cc.INVALID_CLAIM_FILTER, http.StatusBadRequest)
		return
	}
	q.From, q.To = from, to

	page, err := h.claimsService.List(ctx, q)
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, page)
}

// handleExport: GET /admin/account-claims/export?status=&q=&month=&year= - the
// matching claims (every one, not a page) as an Excel file download. status is
// all, pending, approved or rejected.
func (h *ClaimsHandler) handleExport(ctx *gin.Context) {
	q := models.ClaimListQuery{
		Status: ctx.DefaultQuery("status", cc.FILTER_ALL),
		Search: ctx.Query("q"),
	}
	from, to, ok := utils.ParsePeriod(ctx.Query("month"), ctx.Query("year"))
	if !ok || !utils.IsTabFilter(models.Statuses, q.Status) {
		loggers.GetCommonError(ctx, cc.INVALID_CLAIM_FILTER, http.StatusBadRequest)
		return
	}
	q.From, q.To = from, to

	file, name, err := h.claimsService.Export(ctx, q)
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	ctx.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	ctx.Header("Cache-Control", "no-store")
	ctx.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", file)
}

// handleGet: GET /admin/account-claims/:id
func (h *ClaimsHandler) handleGet(ctx *gin.Context) {
	c, err := h.claimsService.Get(ctx, ctx.Param("id"))
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handlePhoto: GET /admin/account-claims/:id/photos/:kind - the selfie or the ID
// photo the member uploaded (kind is "selfie" or "id"), streamed from the private
// blob store so its URL and token never reach the browser.
func (h *ClaimsHandler) handlePhoto(ctx *gin.Context) {
	p, err := h.claimsService.Photo(ctx, ctx.Param("id"), ctx.Param("kind"))
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "private, no-store")
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Data(http.StatusOK, p.ContentType, p.Data)
}

// handleApprove: PUT /admin/account-claims/:id/approve
func (h *ClaimsHandler) handleApprove(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}

	c, err := h.claimsService.Approve(ctx, ctx.Param("id"), actor)
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleReject: PUT /admin/account-claims/:id/reject {reason}
func (h *ClaimsHandler) handleReject(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}

	var req models.RejectClaimRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}

	c, err := h.claimsService.Reject(ctx, ctx.Param("id"), &req, actor)
	if err != nil {
		writeClaimError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleDelete: DELETE /admin/account-claims/:id - approved or rejected only.
func (h *ClaimsHandler) handleDelete(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}

	if err := h.claimsService.Delete(ctx, ctx.Param("id"), actor); err != nil {
		writeClaimError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, nil)
}

func writeClaimError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, cc.ErrClaimNotFound), errors.Is(err, cc.ErrClaimPhotoNotFound):
		loggers.GetCommonError(ctx, err.Error(), http.StatusNotFound)
	case errors.Is(err, cc.ErrClaimAlreadyReviewed),
		errors.Is(err, cc.ErrClaimStillPending),
		errors.Is(err, cc.ErrClaimNoPortalAccount),
		errors.Is(err, cc.ErrPortalEmailTaken):
		loggers.GetCommonError(ctx, err.Error(), http.StatusConflict)
	case errors.Is(err, cc.ErrClaimPhotoUnavailable):
		loggers.GetCommonError(ctx, cc.CLAIM_PHOTO_UNAVAILABLE, http.StatusBadGateway)
	case errors.Is(err, cc.ErrClaimInvalidContact):
		loggers.GetCommonError(ctx, err.Error(), http.StatusBadRequest)
	default:
		loggers.GetCommonError(ctx, err.Error(), http.StatusInternalServerError)
	}
}

func atoiOr(s string, fallback int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return fallback
}
