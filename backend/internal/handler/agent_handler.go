package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// AgentHandler 是二级代理面板的接口。
// 代理 ID 只从登录态取，不接受请求参数，避免代理之间互相看到数据。
type AgentHandler struct {
	agentService *service.AgentService
}

func NewAgentHandler(agentService *service.AgentService) *AgentHandler {
	return &AgentHandler{agentService: agentService}
}

// GetOverview GET /api/v1/agent/overview
func (h *AgentHandler) GetOverview(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	overview, err := h.agentService.GetOverview(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, overview)
}

// ListPrices GET /api/v1/agent/prices
func (h *AgentHandler) ListPrices(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	prices, err := h.agentService.ListPrices(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, prices)
}

// ListPlans GET /api/v1/agent/plans
func (h *AgentHandler) ListPlans(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	plans, err := h.agentService.ListPlans(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, plans)
}

// ListCustomers GET /api/v1/agent/customers
func (h *AgentHandler) ListCustomers(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agentService.ListCustomers(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

// ListLedger GET /api/v1/agent/ledger
func (h *AgentHandler) ListLedger(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agentService.ListLedger(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

type setAgentMarkupRequest struct {
	GroupID *int64   `json:"group_id"`
	Markup  *float64 `json:"markup"`
}

// SetMarkup PUT /api/v1/agent/markup
// group_id 为空表示默认倍率，markup 为空表示该分组恢复默认倍率。
func (h *AgentHandler) SetMarkup(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	var req setAgentMarkupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.agentService.SetMarkup(c.Request.Context(), userID, req.GroupID, req.Markup); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "ok"})
}

// GetDomain GET /api/v1/agent/domain
func (h *AgentHandler) GetDomain(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	binding, err := h.agentService.GetDomainBinding(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, binding)
}

type requestAgentDomainRequest struct {
	Domain string `json:"domain"`
}

// RequestDomain PUT /api/v1/agent/domain
func (h *AgentHandler) RequestDomain(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	var req requestAgentDomainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	binding, err := h.agentService.RequestDomain(c.Request.Context(), userID, req.Domain)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, binding)
}

// CheckDomain POST /api/v1/agent/domain/check
func (h *AgentHandler) CheckDomain(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	check, err := h.agentService.CheckDomain(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, check)
}

// GetBrand GET /api/v1/agent/brand
func (h *AgentHandler) GetBrand(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	brand, err := h.agentService.GetBrand(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, brand)
}

// SetBrand PUT /api/v1/agent/brand
func (h *AgentHandler) SetBrand(c *gin.Context) {
	userID, ok := agentUserID(c)
	if !ok {
		return
	}
	var brand service.AgentBrand
	if err := c.ShouldBindJSON(&brand); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.agentService.SetBrand(c.Request.Context(), userID, brand); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	// 直接返回最新状态，前端才知道是已生效还是待审核
	h.GetBrand(c)
}

// AllowCertificate GET /api/v1/agent-domains/check?domain=
// 给 Caddy 的 on_demand_tls ask 用：200 表示可以给这个域名申请证书，其余状态一律拒绝。
func (h *AgentHandler) AllowCertificate(c *gin.Context) {
	ok, err := h.agentService.IsAgentDomain(c.Request.Context(), c.Query("domain"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !ok {
		response.NotFound(c, "Unknown domain")
		return
	}
	response.Success(c, gin.H{"domain": c.Query("domain")})
}

func agentUserID(c *gin.Context) (int64, bool) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}
