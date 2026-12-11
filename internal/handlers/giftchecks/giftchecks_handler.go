package handlers

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	cc "fairchild-admin-panel-be/internal/constants"
	middlewares "fairchild-admin-panel-be/internal/middlewares"
	caps "fairchild-admin-panel-be/internal/models/capabilities"
	models "fairchild-admin-panel-be/internal/models/giftchecks"
	service "fairchild-admin-panel-be/internal/services/giftchecks"
	"fairchild-admin-panel-be/internal/utils"
	loggers "fairchild-admin-panel-be/internal/utils/loggers"

	"github.com/gin-gonic/gin"
)

const (
	defaultPageSize = 15
	maxPageSize     = 100
)

type GiftChecksHandler struct {
	service *service.GiftChecksService
}

func NewHandler(service *service.GiftChecksService) *GiftChecksHandler {
	return &GiftChecksHandler{service: service}
}

// RegisterRoutes mounts onto the already-guarded /admin group. The gift
// check audit log is served by the audit handler.
func (h *GiftChecksHandler) RegisterRoutes(admin *gin.RouterGroup) {
	need := middlewares.RequireCapability
	admin.GET("/gift-checks", need(caps.GiftChecksView), h.handleList)
	admin.GET("/gift-checks/pulse", need(caps.GiftChecksView), h.handlePulse)
	admin.POST("/gift-checks/scan", need(caps.GiftChecksClaim), h.handleScan)
	admin.GET("/gift-checks/export", need(caps.GiftChecksController), h.handleExport)
	admin.GET("/gift-checks/control", need(caps.GiftChecksController), h.handleGetControl)
	admin.PUT("/gift-checks/control", need(caps.GiftChecksControl), h.handleSetControl)
	admin.POST("/gift-checks/lookup", need(caps.GiftChecksClaim), h.handleLookup)
	admin.GET("/gift-checks/list", need(caps.GiftChecksListView), h.handleListSummary)
	admin.POST("/gift-checks/list/check", need(caps.GiftChecksListManage), h.handleListCheck)
	admin.PUT("/gift-checks/list", need(caps.GiftChecksListManage), h.handleListSave)
	admin.GET("/gift-checks/rfid", need(caps.GiftChecksListView), h.handleRFIDSummary)
	admin.POST("/gift-checks/rfid/check", need(caps.GiftChecksListManage), h.handleRFIDCheck)
	admin.PUT("/gift-checks/rfid", need(caps.GiftChecksListManage), h.handleRFIDSave)
	admin.POST("/gift-checks/list/clear", need(caps.GiftChecksReset), h.handleListClear)
	admin.POST("/gift-checks/reset", need(caps.GiftChecksReset), h.handleReset)
	admin.POST("/gift-checks/:memberNo/qr", need(caps.GiftChecksClaim), h.handleQRCode)
	admin.PUT("/gift-checks/:memberNo/claim", h.handleSetClaim)
}

// handleGetControl: GET /admin/gift-checks/control
func (h *GiftChecksHandler) handleGetControl(ctx *gin.Context) {
	c, err := h.service.Control(ctx)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleSetControl: PUT /admin/gift-checks/control {enabled, password} - turns
// the gift check period on or off, with the admin's own password.
func (h *GiftChecksHandler) handleSetControl(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SetControlRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	c, err := h.service.SetControl(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleExport: GET /admin/gift-checks/export?status=all|claimed|unclaimed|ineligible
// - the members in that tab (every one, not a page) as an Excel file download.
func (h *GiftChecksHandler) handleExport(ctx *gin.Context) {
	status := ctx.DefaultQuery("status", models.TabAll)
	if !slices.Contains(models.Tabs, status) {
		loggers.GetCommonError(ctx, cc.INVALID_GIFT_CHECK_FILTER, http.StatusBadRequest)
		return
	}
	file, name, err := h.service.Export(ctx, status)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	ctx.Header("Cache-Control", "no-store")
	ctx.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", file)
}

// handleLookup: POST /admin/gift-checks/lookup {code} - reads a scanned code
// and says whose it is, without claiming (the panel's "test scanner").
func (h *GiftChecksHandler) handleLookup(ctx *gin.Context) {
	var req models.ScanRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	result, err := h.service.Lookup(ctx, req.Code)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, result)
}

// handleQRCode: POST /admin/gift-checks/:memberNo/qr - the code on the
// member's printed ID, for the panel to draw as a QR code. A POST because
// every view is audited.
func (h *GiftChecksHandler) handleQRCode(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	result, err := h.service.QRCode(ctx, ctx.Param("memberNo"), actor)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, result)
}

// handleReset: POST /admin/gift-checks/reset {password} - every member can
// claim again, once the gift check period has ended. Needs the admin's own
// password.
func (h *GiftChecksHandler) handleReset(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.ResetRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	result, err := h.service.Reset(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, result)
}

// handleList: GET /admin/gift-checks?status=all|claimed|unclaimed|ineligible&q=&page=&pageSize=
func (h *GiftChecksHandler) handleList(ctx *gin.Context) {
	q := models.GiftCheckListQuery{
		Status:   ctx.DefaultQuery("status", models.TabAll),
		Search:   ctx.Query("q"),
		Page:     max(1, atoiOr(ctx.Query("page"), 1)),
		PageSize: min(max(1, atoiOr(ctx.Query("pageSize"), defaultPageSize)), maxPageSize),
	}
	if !slices.Contains(models.Tabs, q.Status) {
		loggers.GetCommonError(ctx, cc.INVALID_GIFT_CHECK_FILTER, http.StatusBadRequest)
		return
	}
	page, err := h.service.List(ctx, q)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, page)
}

// handleScan: POST /admin/gift-checks/scan {code} - claims the gift check of
// the member whose ID's QR code was scanned. Always 200 with an outcome
// (claimed, already_claimed, not_eligible, unknown_code), so the scan page
// can show each one.
func (h *GiftChecksHandler) handleScan(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.ScanRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	result, err := h.service.Scan(ctx, req.Code, actor)
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, result)
}

// handleSetClaim: PUT /admin/gift-checks/:memberNo/claim {claimed} - marks
// the member's gift check claimed by hand (giftchecks.claim), or undoes it
// (giftchecks.undo).
func (h *GiftChecksHandler) handleSetClaim(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SetClaimRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}

	// The capability depends on the action, so it's checked here.
	key := caps.GiftChecksClaim
	if !*req.Claimed {
		key = caps.GiftChecksUndo
	}
	middlewares.RequireCapability(key)(ctx)
	if ctx.IsAborted() {
		return
	}

	var (
		member *models.GiftCheckMember
		err    error
	)
	if *req.Claimed {
		member, err = h.service.Claim(ctx, ctx.Param("memberNo"), actor)
	} else {
		member, err = h.service.Unclaim(ctx, ctx.Param("memberNo"), actor)
	}
	if err != nil {
		writeError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, member)
}

func writeError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, cc.ErrGiftCheckMemberNotFound):
		loggers.GetCommonError(ctx, err.Error(), http.StatusNotFound)
	case errors.Is(err, cc.ErrMasterListInvalid):
		loggers.GetCommonError(ctx, err.Error(), http.StatusBadRequest)
	case errors.Is(err, cc.ErrGiftCheckNotEligible):
		loggers.GetCommonError(ctx, err.Error(), http.StatusConflict)
	// 403, not 401: the panel treats 401 as an expired session and signs out.
	case errors.Is(err, cc.ErrPasswordIncorrect):
		loggers.GetCommonError(ctx, err.Error(), http.StatusForbidden)
	case errors.Is(err, cc.ErrAccountTemporarilyLocked):
		loggers.GetCommonError(ctx, err.Error(), http.StatusTooManyRequests)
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

// handlePulse: GET /admin/gift-checks/pulse - changes whenever the Gift Checks
// counts could have, so the page can refresh itself when another device scans.
func (h *GiftChecksHandler) handlePulse(ctx *gin.Context) {
	p, err := h.service.Pulse(ctx)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	loggers.SuccessResponse(ctx, p)
}
