package handlers

import (
	"errors"
	caps "fairchild-admin-panel-be/internal/models/capabilities"
	"net/http"
	"slices"
	"strconv"

	cc "fairchild-admin-panel-be/internal/constants"
	middlewares "fairchild-admin-panel-be/internal/middlewares"
	models "fairchild-admin-panel-be/internal/models/voters"
	service "fairchild-admin-panel-be/internal/services/voters"
	"fairchild-admin-panel-be/internal/utils"
	loggers "fairchild-admin-panel-be/internal/utils/loggers"

	"github.com/gin-gonic/gin"
)

const (
	defaultPageSize = 15
	maxPageSize     = 100
)

type VotersHandler struct {
	votersService *service.VotersService
}

func NewHandler(votersService *service.VotersService) *VotersHandler {
	return &VotersHandler{votersService: votersService}
}

// RegisterRoutes mounts onto the already-guarded /admin group. Uploading a
// new list (only while the election is on) and turning the election on or
// off or resetting everyone to non-voting (both with the user's own
// password) are admins only unless allowed for staff on the Capabilities
// page. Whether the election is on is open to every panel user: the sidebar
// reads it.
func (h *VotersHandler) RegisterRoutes(admin *gin.RouterGroup) {
	need := middlewares.RequireCapability
	admin.GET("/voters", need(caps.ElectionMembersView), h.handleList)
	admin.GET("/voters/master-list", need(caps.ElectionControllerView, caps.ElectionMembersView, caps.MasterListView), h.handleSummary)
	admin.GET("/voters/stats", need(caps.ElectionControllerView), h.handleStats)
	admin.POST("/voters/master-list/check", need(caps.MasterListManage), h.handleCheck)
	admin.PUT("/voters/master-list", need(caps.MasterListManage), h.handleSave)
	admin.GET("/voters/token-list", need(caps.ElectionControllerView, caps.ElectionMembersView, caps.MasterListView), h.handleTokenListSummary)
	admin.POST("/voters/token-list/check", need(caps.MasterListManage), h.handleTokenListCheck)
	admin.PUT("/voters/token-list", need(caps.MasterListManage), h.handleTokenListSave)
	admin.PUT("/voters/:accountId/voting", need(caps.MasterListManage), h.handleSetVoting)
	admin.GET("/voters/token-claims", need(caps.ElectionControllerView, caps.ElectionMembersView), h.handleTokenClaims)
	admin.PUT("/voters/:accountId/token-claim", need(caps.MasterListManage), h.handleSetTokenClaim)
	admin.POST("/voters/token-claims/reset", need(caps.ElectionControl), h.handleResetTokenClaims)
	admin.POST("/voters/master-list/reset", need(caps.ElectionControl), h.handleReset)
	admin.GET("/election-control", h.handleGetControl)
	admin.PUT("/election-control", need(caps.ElectionControl), h.handleSetControl)
}

// handleGetControl: GET /admin/election-control
func (h *VotersHandler) handleGetControl(ctx *gin.Context) {
	c, err := h.votersService.ElectionControl(ctx)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleSetControl: PUT /admin/election-control {enabled, password}
func (h *VotersHandler) handleSetControl(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SetElectionControlRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	c, err := h.votersService.SetElectionControl(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, c)
}

// handleList: GET /admin/voters?status=all|eligible|ineligible&q=&page=&pageSize=
func (h *VotersHandler) handleList(ctx *gin.Context) {
	q := models.VoterListQuery{
		Status:   ctx.DefaultQuery("status", models.VoterAll),
		Search:   ctx.Query("q"),
		Page:     max(1, atoiOr(ctx.Query("page"), 1)),
		PageSize: min(max(1, atoiOr(ctx.Query("pageSize"), defaultPageSize)), maxPageSize),
	}
	if !slices.Contains(models.VoterStatuses, q.Status) {
		loggers.GetCommonError(ctx, cc.INVALID_VOTER_FILTER, http.StatusBadRequest)
		return
	}
	page, err := h.votersService.List(ctx, q)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, page)
}

// handleSummary: GET /admin/voters/master-list
func (h *VotersHandler) handleSummary(ctx *gin.Context) {
	s, err := h.votersService.Summary(ctx)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleCheck: POST /admin/voters/master-list/check (multipart, field
// "file") - reads the file and reports which members have a portal account.
// Nothing is saved.
func (h *VotersHandler) handleCheck(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, models.MaxMasterListBytes+(1<<20))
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

	check, err := h.votersService.CheckMasterList(ctx, header.Filename, file)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, check)
}

// handleSave: PUT /admin/voters/master-list {fileName, members}
func (h *VotersHandler) handleSave(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SaveMasterListRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.SaveMasterList(ctx, &req, actor)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleTokenListSummary: GET /admin/voters/token-list
func (h *VotersHandler) handleTokenListSummary(ctx *gin.Context) {
	s, err := h.votersService.TokenListSummary(ctx)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleTokenListCheck: POST /admin/voters/token-list/check (multipart, field
// "file") - reads the token file and reports which members have a portal
// account and what they're owed. Nothing is saved.
func (h *VotersHandler) handleTokenListCheck(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, models.MaxMasterListBytes+(1<<20))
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

	check, err := h.votersService.CheckTokenList(ctx, header.Filename, file)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, check)
}

// handleTokenListSave: PUT /admin/voters/token-list {fileName, members}
func (h *VotersHandler) handleTokenListSave(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SaveTokenListRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.SaveTokenList(ctx, &req, actor)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleSetVoting: PUT /admin/voters/:accountId/voting {category, reasons}
// (or {voting}) - puts the member on the master list as voting, non-voting
// or ineligible (with at least one reason).
func (h *VotersHandler) handleSetVoting(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SetVotingRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.SetVoting(ctx, ctx.Param("accountId"), req, actor)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleTokenClaims: GET /admin/voters/token-claims
func (h *VotersHandler) handleTokenClaims(ctx *gin.Context) {
	s, err := h.votersService.TokenClaims(ctx)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleSetTokenClaim: PUT /admin/voters/:accountId/token-claim {claimed} -
// marks the member's election tokens claimed this year, or undoes it.
func (h *VotersHandler) handleSetTokenClaim(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.SetTokenClaimRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.SetTokenClaim(ctx, ctx.Param("accountId"), *req.Claimed, actor)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleResetTokenClaims: POST /admin/voters/token-claims/reset {password} -
// every member can claim their tokens again.
func (h *VotersHandler) handleResetTokenClaims(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.ResetTokenClaimsRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.ResetTokenClaims(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

func writeVoterError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, cc.ErrMasterListInvalid):
		loggers.GetCommonError(ctx, err.Error(), http.StatusBadRequest)
	case errors.Is(err, cc.ErrPortalMemberNotFound):
		loggers.GetCommonError(ctx, err.Error(), http.StatusNotFound)
	// 403, not 401: the panel treats 401 as an expired session and signs out.
	case errors.Is(err, cc.ErrPasswordIncorrect):
		loggers.GetCommonError(ctx, err.Error(), http.StatusForbidden)
	case errors.Is(err, cc.ErrAccountTemporarilyLocked):
		loggers.GetCommonError(ctx, err.Error(), http.StatusTooManyRequests)
	case errors.Is(err, cc.ErrElectionOff):
		loggers.GetCommonError(ctx, err.Error(), http.StatusConflict)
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

// handleReset: POST /admin/voters/master-list/reset {password} - everyone
// becomes non-voting.
func (h *VotersHandler) handleReset(ctx *gin.Context) {
	actor, ok := middlewares.ActorFromContext(ctx)
	if !ok {
		return
	}
	var req models.ResetMasterListRequest
	if !utils.ValidatePayload(ctx, &req) {
		return
	}
	s, err := h.votersService.ResetMasterList(ctx, &req, actor, ctx.Request.UserAgent())
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, s)
}

// handleStats: GET /admin/voters/stats - voting and non-voting members per
// branch.
func (h *VotersHandler) handleStats(ctx *gin.Context) {
	stats, err := h.votersService.Stats(ctx)
	if err != nil {
		writeVoterError(ctx, err)
		return
	}
	loggers.SuccessResponse(ctx, stats)
}
