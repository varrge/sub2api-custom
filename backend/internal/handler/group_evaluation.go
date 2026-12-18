package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/groupeval"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type evaluationStore interface {
	List(context.Context) ([]groupeval.Config, error)
	Get(context.Context, int64) (groupeval.Config, error)
	Save(context.Context, groupeval.Config) (groupeval.Config, error)
	Records(context.Context, int64) ([]groupeval.AuditRecord, error)
	Report(context.Context, int64, int64) (string, string, error)
	DefaultBaseURL(context.Context) string
	RateLimit(context.Context) (groupeval.RateLimitStatus, error)
}

type evaluationClient interface {
	BaseURL() string
	VerifyReport(context.Context, string, string) (groupeval.VerifyReportResult, error)
}

type evaluationRunner interface {
	Start(context.Context, int64, bool, groupeval.RunRequest) error
	Stop()
}

type GroupEvaluationHandler struct {
	store    evaluationStore
	client   evaluationClient
	runner   evaluationRunner
	groups   channelMonitorV2GroupAuthorizer
	settings *service.SettingService
}

func NewGroupEvaluationHandler(db *sql.DB, groups *service.APIKeyService, settings *service.SettingService, encryptor service.SecretEncryptor) *GroupEvaluationHandler {
	store := groupeval.NewStore(db, encryptor, settings.GetAPIBaseURL)
	client := groupeval.NewClient("")
	h := &GroupEvaluationHandler{store: store, client: client, groups: groups, settings: settings}
	h.runner = groupeval.NewRunner(store, client, func(ctx context.Context) bool {
		return settings != nil && settings.GetChannelMonitorRuntime(ctx).Enabled
	})
	return h
}

func (h *GroupEvaluationHandler) Stop() {
	if h != nil && h.runner != nil {
		h.runner.Stop()
	}
}

// Guard is also used for admin requests, so a disabled feature never starts
// expensive work and restricted machine keys cannot gain implicit new powers.
func (h *GroupEvaluationHandler) Guard(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Error(c, http.StatusForbidden, "Group evaluation requires an administrator browser session")
		c.Abort()
		return
	}
	if h.settings == nil || !h.settings.GetChannelMonitorRuntime(c.Request.Context()).Enabled {
		response.NotFound(c, "Channel monitor is disabled")
		c.Abort()
	}
}

func evaluationResult(c *gin.Context, v any, err error) {
	c.Header("Cache-Control", "private, no-store")
	switch {
	case errors.Is(err, groupeval.ErrRateLimited):
		var rate *groupeval.RateLimitError
		seconds := "60"
		if errors.As(err, &rate) && rate.RetryAfter > 0 {
			seconds = strconv.Itoa(rate.RetryAfter)
		}
		c.Header("Retry-After", seconds)
		response.ErrorWithDetails(c, http.StatusTooManyRequests, "检测创建过于频繁，请在 "+seconds+" 秒后重试",
			"GROUP_EVALUATION_RATE_LIMITED", map[string]string{"retry_after_seconds": seconds})
	case err == nil:
		response.Success(c, v)
	case errors.Is(err, groupeval.ErrInvalid):
		response.BadRequest(c, "请检查检测地址、密钥、模型、协议、检测项目、超时（10–600 秒）、间隔（60–86400 秒）与每日上限（1–200）")
	case errors.Is(err, groupeval.ErrNotFound):
		response.NotFound(c, "检测不存在或无权访问")
	case errors.Is(err, groupeval.ErrConflict):
		response.Error(c, http.StatusConflict, "设置已变更，请刷新后重试")
	case errors.Is(err, groupeval.ErrBusy):
		response.Error(c, http.StatusConflict, "检测正在执行或并发已满，请稍后重试")
	case errors.Is(err, groupeval.ErrDisabled):
		response.Error(c, http.StatusForbidden, "该分组尚未配置检测模型和密钥，或检测服务已停用")
	case errors.Is(err, groupeval.ErrBudget):
		response.Error(c, http.StatusTooManyRequests, "该分组今日检测请求额度不足")
	default:
		response.InternalError(c, "检测服务暂时不可用")
	}
}

func groupEvaluationID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "分组编号无效")
		return 0, false
	}
	return id, true
}

func (h *GroupEvaluationHandler) scope(c *gin.Context) (map[int64]bool, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Authentication required")
		return nil, false
	}
	if h.groups == nil {
		response.InternalError(c, "Group authorization unavailable")
		return nil, false
	}
	groups, err := h.groups.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.InternalError(c, "Group authorization unavailable")
		return nil, false
	}
	allowed := make(map[int64]bool, len(groups))
	for _, group := range groups {
		allowed[group.ID] = true
	}
	return allowed, true
}

func (h *GroupEvaluationHandler) List(c *gin.Context) {
	allowed, ok := h.scope(c)
	if !ok {
		return
	}
	configs, err := h.store.List(c.Request.Context())
	if err != nil {
		evaluationResult(c, nil, err)
		return
	}
	items := []map[string]any{}
	for _, cfg := range configs {
		if allowed[cfg.GroupID] && cfg.Enabled {
			items = append(items, cfg.Public())
		}
	}
	evaluationResult(c, gin.H{"items": items}, nil)
}

func (h *GroupEvaluationHandler) adminResult(c *gin.Context, data gin.H, err error) {
	if err == nil {
		ctx := c.Request.Context()
		data["default_base_url"] = h.store.DefaultBaseURL(ctx)
		data["chanshui_base_url"] = h.client.BaseURL()
		data["rate_limit"], err = h.store.RateLimit(ctx)
	}
	evaluationResult(c, data, err)
}

func (h *GroupEvaluationHandler) AdminList(c *gin.Context) {
	items, err := h.store.List(c.Request.Context())
	h.adminResult(c, gin.H{"items": items}, err)
}

func (h *GroupEvaluationHandler) config(c *gin.Context, admin bool) (groupeval.Config, bool) {
	id, ok := groupEvaluationID(c)
	if !ok {
		return groupeval.Config{}, false
	}
	if !admin {
		allowed, ok := h.scope(c)
		if !ok {
			return groupeval.Config{}, false
		}
		if !allowed[id] {
			evaluationResult(c, nil, groupeval.ErrNotFound)
			return groupeval.Config{}, false
		}
	}
	cfg, err := h.store.Get(c.Request.Context(), id)
	if err == nil && !admin && !cfg.Enabled {
		err = groupeval.ErrNotFound
	}
	if err != nil {
		evaluationResult(c, nil, err)
		return groupeval.Config{}, false
	}
	return cfg, true
}

func (h *GroupEvaluationHandler) Get(c *gin.Context)      { h.get(c, false) }
func (h *GroupEvaluationHandler) AdminGet(c *gin.Context) { h.get(c, true) }
func (h *GroupEvaluationHandler) get(c *gin.Context, admin bool) {
	cfg, ok := h.config(c, admin)
	if !ok {
		return
	}
	records, err := h.store.Records(c.Request.Context(), cfg.GroupID)
	if admin {
		h.adminResult(c, gin.H{"group": cfg, "records": records}, err)
		return
	}
	for i, r := range records {
		records[i] = r.PublicAuditRecord(cfg.ShowReportLink)
	}
	evaluationResult(c, gin.H{"group": cfg.Public(), "records": records}, err)
}

func (h *GroupEvaluationHandler) Verify(c *gin.Context)      { h.verify(c, false) }
func (h *GroupEvaluationHandler) AdminVerify(c *gin.Context) { h.verify(c, true) }
func (h *GroupEvaluationHandler) verify(c *gin.Context, admin bool) {
	cfg, ok := h.config(c, admin)
	if !ok {
		return
	}
	if !admin && !cfg.ShowReportLink {
		evaluationResult(c, nil, groupeval.ErrNotFound)
		return
	}
	recordID, err := strconv.ParseInt(c.Param("record_id"), 10, 64)
	if err != nil || recordID <= 0 {
		response.BadRequest(c, "检测记录编号无效")
		return
	}
	ctx := c.Request.Context()
	reportID, sig, err := h.store.Report(ctx, cfg.GroupID, recordID)
	if err != nil {
		evaluationResult(c, nil, err)
		return
	}
	result, err := h.client.VerifyReport(ctx, reportID, sig)
	evaluationResult(c, result, err)
}

func (h *GroupEvaluationHandler) Save(c *gin.Context) {
	id, ok := groupEvaluationID(c)
	if !ok {
		return
	}
	cfg := groupeval.DefaultConfig(id, "")
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil || !utf8.Valid(raw) || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &cfg) != nil {
		response.BadRequest(c, "检测设置格式无效或过大")
		return
	}
	if cfg.APIKey != "" && h.settings != nil && !h.settings.IsTotpEncryptionKeyConfigured() {
		response.BadRequest(c, "请先配置固定的 TOTP_ENCRYPTION_KEY，避免服务重启后无法解密检测密钥")
		return
	}
	cfg.GroupID = id
	result, err := h.store.Save(c.Request.Context(), cfg)
	evaluationResult(c, result, err)
}

func (h *GroupEvaluationHandler) Run(c *gin.Context) {
	id, ok := groupEvaluationID(c)
	if !ok {
		return
	}
	var req groupeval.RunRequest
	if c.Request.Body != nil {
		raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
		if err != nil {
			response.BadRequest(c, "检测请求格式无效或过大")
			return
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				response.BadRequest(c, "检测请求格式无效")
				return
			}
			if err := d.Decode(&req); err != nil || d.Decode(new(any)) != io.EOF {
				response.BadRequest(c, "检测请求格式无效")
				return
			}
		}
	}
	if err := h.runner.Start(c.Request.Context(), id, false, req); err != nil {
		evaluationResult(c, nil, err)
		return
	}
	response.Accepted(c, gin.H{"accepted": true})
}
