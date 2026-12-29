package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// AgentHandler 是管理后台的二级代理管理：开通停用、进货折扣、净利、结算登记、品牌审核。
type AgentHandler struct {
	agentService *service.AgentService
}

func NewAgentHandler(agentService *service.AgentService) *AgentHandler {
	return &AgentHandler{agentService: agentService}
}

type createAgentRequest struct {
	UserID     int64   `json:"user_id" binding:"required"`
	CostRate   float64 `json:"cost_rate" binding:"required"`
	Domain     string  `json:"domain"`
	FreezeDays *int    `json:"freeze_days"`
}

type updateAgentRequest struct {
	Status     *string `json:"status"`
	Domain     *string `json:"domain"`
	FreezeDays *int    `json:"freeze_days"`
}

// setAgentCostRateRequest 中 group_id 为空表示默认折扣，cost_rate 为空表示该分组恢复默认折扣。
type setAgentCostRateRequest struct {
	GroupID  *int64   `json:"group_id"`
	CostRate *float64 `json:"cost_rate"`
}

type addAgentLedgerRequest struct {
	Kind      string  `json:"kind" binding:"required"`
	Amount    float64 `json:"amount" binding:"required"`
	Note      string  `json:"note"`
	RequestID string  `json:"request_id" binding:"required"`
}

// List GET /api/v1/admin/agents
func (h *AgentHandler) List(c *gin.Context) {
	agents, err := h.agentService.AdminList(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, agents)
}

// Create POST /api/v1/admin/agents
func (h *AgentHandler) Create(c *gin.Context) {
	var req createAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	input := service.AgentCreateInput{
		UserID:     req.UserID,
		CostRate:   req.CostRate,
		Domain:     req.Domain,
		FreezeDays: service.AgentFreezeDaysDefault,
	}
	if req.FreezeDays != nil {
		input.FreezeDays = *req.FreezeDays
	}
	h.respond(c, req.UserID, h.agentService.AdminCreate(c.Request.Context(), input))
}

// Update PATCH /api/v1/admin/agents/:user_id
func (h *AgentHandler) Update(c *gin.Context) {
	userID, ok := parseAgentUserID(c)
	if !ok {
		return
	}
	var req updateAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	h.respond(c, userID, h.agentService.AdminUpdate(c.Request.Context(), userID, service.AgentUpdateInput{
		Status:     req.Status,
		Domain:     req.Domain,
		FreezeDays: req.FreezeDays,
	}))
}

// SetCostRate PUT /api/v1/admin/agents/:user_id/cost-rate
func (h *AgentHandler) SetCostRate(c *gin.Context) {
	userID, ok := parseAgentUserID(c)
	if !ok {
		return
	}
	var req setAgentCostRateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	h.respond(c, userID, h.agentService.AdminSetCostRate(c.Request.Context(), userID, req.GroupID, req.CostRate))
}

// ListGroups GET /api/v1/admin/agents/:user_id/groups
func (h *AgentHandler) ListGroups(c *gin.Context) {
	userID, ok := parseAgentUserID(c)
	if !ok {
		return
	}
	groups, err := h.agentService.AdminListGroups(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, groups)
}

// ListLedger GET /api/v1/admin/agents/:user_id/ledger
func (h *AgentHandler) ListLedger(c *gin.Context) {
	userID, ok := parseAgentUserID(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agentService.AdminListLedger(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

// AddLedgerEntry POST /api/v1/admin/agents/:user_id/ledger
func (h *AgentHandler) AddLedgerEntry(c *gin.Context) {
	userID, ok := parseAgentUserID(c)
	if !ok {
		return
	}
	var req addAgentLedgerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	h.respond(c, userID, h.agentService.AdminAddLedgerEntry(c.Request.Context(), service.AgentLedgerInput{
		AgentID:   userID,
		Kind:      req.Kind,
		Amount:    req.Amount,
		Note:      req.Note,
		RequestID: req.RequestID,
	}))
}

type agentDomainTargetPayload struct {
	Target string `json:"target"`
}

// GetDomainTarget GET /api/v1/admin/agents/domain-target
func (h *AgentHandler) GetDomainTarget(c *gin.Context) {
	response.Success(c, agentDomainTargetPayload{Target: h.agentService.AdminGetDomainTarget(c.Request.Context())})
}

// SetDomainTarget PUT /api/v1/admin/agents/domain-target
func (h *AgentHandler) SetDomainTarget(c *gin.Context) {
	var req agentDomainTargetPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.agentService.AdminSetDomainTarget(c.Request.Context(), req.Target); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.GetDomainTarget(c)
}

type rejectAgentBrandRequest struct {
	Reason string `json:"reason"`
}

// ListBrandReviews GET /api/v1/admin/agents/brand-reviews
func (h *AgentHandler) ListBrandReviews(c *gin.Context) {
	reviews, err := h.agentService.AdminListBrandReviews(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, reviews)
}

// ApproveBrand POST /api/v1/admin/agents/brand-reviews/:id/approve
func (h *AgentHandler) ApproveBrand(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	h.respondBrandReview(c, id, h.agentService.AdminApproveBrand(c.Request.Context(), id))
}

// RejectBrand POST /api/v1/admin/agents/brand-reviews/:id/reject
func (h *AgentHandler) RejectBrand(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	var req rejectAgentBrandRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	h.respondBrandReview(c, id, h.agentService.AdminRejectBrand(c.Request.Context(), id, req.Reason))
}

func (h *AgentHandler) respondBrandReview(c *gin.Context, id int64, err error) {
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": id})
}

func (h *AgentHandler) respond(c *gin.Context, userID int64, err error) {
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"user_id": userID})
}

func parseAgentUserID(c *gin.Context) (int64, bool) {
	return parsePositiveIDParam(c, "user_id")
}
