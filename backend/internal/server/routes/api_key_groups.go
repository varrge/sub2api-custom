package routes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type apiKeyGroupRouting struct {
	keys          apiKeyGroupReader
	subscriptions apiKeyGroupSubscriptions
	handlers      *handler.Handlers
	prober        apiKeyGroupProber
	composite     *service.CompositeRouteResolver
	cfg           *config.Config
}

type apiKeyGroupReader interface {
	GetByKey(context.Context, string) (*service.APIKey, error)
	GetAvailableGroups(context.Context, int64) ([]service.Group, error)
}
type apiKeyGroupSubscriptions interface {
	CheckAccountDebt(context.Context, int64) error
	GetActiveSubscription(context.Context, int64, int64) (*service.UserSubscription, error)
	ValidateAndCheckLimits(*service.UserSubscription, *service.Group) (bool, error)
	EnsureWindowMaintenance(context.Context, *service.UserSubscription) (*service.UserSubscription, error)
}
type apiKeyGroupProber interface {
	ProbeAPIKeyGroup(context.Context, *service.APIKey, service.APIKeyGroupRequest, *gin.Context, []byte) (bool, bool, error)
}

func (r *apiKeyGroupRouting) wrap(auth gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		middleware.InstallAPIKeyGroupResolver(c, r.resolve)
		middleware.InstallAPIKeyPinnedRevalidator(c, r.revalidatePinned)
		auth(c)
	}
}

// A continuing session keeps its original upstream. Refresh authority and
// entitlement without probing or charging a new scheduling/RPM attempt.
func (r *apiKeyGroupRouting) revalidatePinned(c *gin.Context, key *service.APIKey) (*service.APIKey, error) {
	fresh, err := r.keys.GetByKey(c.Request.Context(), key.Key)
	if err != nil {
		return nil, err
	}
	if !apiKeySessionCredentialActive(fresh) || (r.cfg == nil || r.cfg.RunMode != config.RunModeSimple) && (!fresh.IsActive() || fresh.IsExpired() || fresh.IsQuotaExhausted()) {
		return nil, groupRoutingError(403, "SESSION_KEY_UNAVAILABLE", "Session key is no longer eligible")
	}
	var group *service.Group
	if key.GroupID != nil {
		if !fresh.HasGroupID(*key.GroupID) {
			return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group is no longer selected; start a new session")
		}
		for _, candidate := range fresh.Groups {
			if candidate != nil && candidate.ID == *key.GroupID {
				group = candidate
				break
			}
		}
		if group == nil && fresh.Group != nil && fresh.Group.ID == *key.GroupID {
			group = fresh.Group
		}
		if group == nil || !group.IsActive() || !group.IsSubscriptionType() && !fresh.User.CanBindGroup(group.ID, group.IsExclusive) {
			return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group is no longer eligible; start a new session")
		}
		if key.Group != nil && (group.Platform != key.Group.Platform || group.SubscriptionType != key.Group.SubscriptionType) {
			return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group protocol or billing type changed; start a new session")
		}
	} else if len(fresh.ConfiguredGroupIDs()) > 0 {
		return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group changed; start a new session")
	}
	if err = r.checkDebt(c.Request.Context(), fresh.UserID); err != nil {
		return nil, err
	}
	selected := fresh.ForGroup(group)
	ctx := context.WithValue(c.Request.Context(), ctxkey.Group, group)
	if group != nil {
		ctx = service.WithAPIKeySelectedGroup(ctx, group.ID)
	}
	sub, err := r.admit(ctx, selected)
	if err != nil {
		return nil, groupRoutingError(infraerrors.Code(err), "SESSION_GROUP_UNAVAILABLE", err.Error())
	}
	c.Request = c.Request.WithContext(ctx)
	c.Set(string(middleware.ContextKeySubscription), sub)
	return selected, nil
}

func apiKeySessionCredentialActive(key *service.APIKey) bool {
	return key != nil && key.User != nil && key.User.IsActive() && (key.IsActive() || key.Status == service.StatusAPIKeyExpired || key.Status == service.StatusAPIKeyQuotaExhausted)
}

func (r *apiKeyGroupRouting) checkDebt(ctx context.Context, userID int64) error {
	if r.subscriptions == nil || r.cfg != nil && r.cfg.RunMode == config.RunModeSimple {
		return nil
	}
	if err := r.subscriptions.CheckAccountDebt(ctx, userID); err != nil {
		status, code := 503, "BILLING_SERVICE_ERROR"
		if errors.Is(err, service.ErrAccountUsageDebt) {
			status, code = 403, "ACCOUNT_USAGE_DEBT"
		}
		return groupRoutingError(status, code, err.Error())
	}
	return nil
}

func groupRoutingError(status int, code, message string) error {
	return &middleware.APIKeyGroupResolutionError{Status: status, Code: code, Message: message}
}

func groupBodyReadError(c *gin.Context, err error) error {
	if errors.Is(err, pkghttputil.ErrRequestBodyMemoryBudget) {
		c.Header("Retry-After", "1")
		return groupRoutingError(http.StatusServiceUnavailable, "server_error", "Request body buffering capacity is exhausted; retry later")
	}
	failure := pkghttputil.DescribeRequestBodyReadFailure(c.Request, err)
	return groupRoutingError(failure.Status, "INVALID_REQUEST_BODY", failure.Message)
}

func (r *apiKeyGroupRouting) resolve(c *gin.Context, key *service.APIKey) (*service.APIKey, error) {
	if middleware.IsImageCapabilitiesRead(c.Request.Method, c.Request.URL.Path) {
		return key, nil
	}
	// Only the staging store reads multipart uploads: its size, quota and
	// deadline checks must run before the first body read. Model restrictions
	// are evaluated on the subsequent inference request.
	staging := isStagedVideoFilesRoute(c.FullPath())
	deleteStaged := staging && c.Request.Method == http.MethodDelete
	frameBody, framePresent := middleware.APIKeyGroupRequestBody(c)
	// Authentication runs before this resolver. Reject ambiguity before resource
	// lookup, composite mapping, per-group probing or subscription admission.
	if framePresent {
		if err := requestmodel.ValidateStatefulFrame(frameBody); err != nil {
			if gjson.ValidBytes(frameBody) {
				middleware.MarkIngressRejected(c, middleware.IngressRejectConflictingRequestFields)
			}
			return nil, groupRoutingError(http.StatusBadRequest, "invalid_request_error", err.Error())
		}
	} else if !staging && c.Request.Body != nil && (c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut || c.Request.Method == http.MethodPatch) {
		body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			return nil, groupBodyReadError(c, err)
		}
		if doc := requestmodel.TrimUTF8BOM(body); len(doc) != len(body) && requestmodel.LooksLikeJSON(doc) {
			body = doc
		}
		requestmodel.ResetRequestBody(c.Request, body)
		if err := requestmodel.ValidateBody(c.Request.URL.Path, c.GetHeader("Content-Type"), body); err != nil {
			middleware.MarkIngressRejected(c, middleware.IngressRejectConflictingRequestFields)
			return nil, groupRoutingError(http.StatusBadRequest, "invalid_request_error", err.Error())
		}
	}
	if framePresent && r.keys != nil {
		fresh, err := r.keys.GetByKey(c.Request.Context(), key.Key)
		if err != nil {
			return nil, err
		}
		if !apiKeySessionCredentialActive(fresh) {
			return nil, groupRoutingError(403, "SESSION_KEY_UNAVAILABLE", "Session key is no longer active")
		}
		if len(key.ConfiguredGroupIDs()) > 0 && len(fresh.ConfiguredGroupIDs()) == 0 {
			return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session groups were removed; start a new session")
		}
		key = fresh
	}
	if body, present := middleware.APIKeyGroupRequestBody(c); present && key.HasModelRestrictions() {
		for _, model := range requestmodel.FromBodyCandidates(c.Request.URL.Path, "application/json", body) {
			if !key.AllowsModel(model) {
				return nil, groupRoutingError(404, "MODEL_NOT_ALLOWED", fmt.Sprintf("Model %q is not allowed for this API key", model))
			}
		}
	}
	multi := key.MultiGroupEnabled || len(key.GroupIDs) > 1
	// Resource lookups are ownership checks and must precede group/credit checks.
	if r.handlers != nil {
		resolvers := []func(*gin.Context, *service.APIKey) (*service.APIKey, bool, error){}
		if r.handlers.Gateway != nil {
			resolvers = append(resolvers, r.handlers.Gateway.ResolveAPIKeyPinnedGroup)
		}
		if r.handlers.OpenAIGateway != nil {
			resolvers = append(resolvers, r.handlers.OpenAIGateway.ResolveAPIKeyPinnedGroup)
		}
		if r.handlers.AsyncImage != nil {
			resolvers = append(resolvers, r.handlers.AsyncImage.ResolveAPIKeyPinnedGroup)
		}
		if r.handlers.BatchImage != nil {
			resolvers = append(resolvers, r.handlers.BatchImage.ResolveAPIKeyPinnedGroup)
		}
		for _, resolve := range resolvers {
			pinned, historical, err := resolve(c, key)
			if err != nil {
				return nil, groupRoutingError(infraerrors.Code(err), "RESOURCE_GROUP_UNAVAILABLE", infraerrors.Message(err))
			}
			if pinned == nil {
				continue
			}
			if historical {
				middleware.SetAPIKeyHistoricalResource(c)
				return pinned, nil
			}
			if pinned.GroupID == nil && key.GroupID != nil || pinned.GroupID != nil && !key.HasGroupID(*pinned.GroupID) {
				return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group is no longer selected; start a new session")
			}
			if !multi {
				if framePresent {
					return r.revalidatePinned(c, pinned)
				}
				return pinned, nil
			}
			if pinned.GroupID == nil {
				return nil, groupRoutingError(403, "SESSION_GROUP_UNAVAILABLE", "Session group is unavailable")
			}
			c.Set("api_key_pinned_group_id", *pinned.GroupID)
			break
		}
	}
	if c.Request.Method == http.MethodGet && strings.TrimRight(c.Request.URL.Path, "/") == "/v1beta/cachedContents" {
		return r.geminiCacheCatalog(c, key)
	}
	if !multi || len(key.ConfiguredGroupIDs()) == 0 {
		if key.GroupID != nil && c.Request.Method == http.MethodGet && strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") {
			if framePresent {
				return r.revalidatePinned(c, key)
			}
			middleware.DeferAPIKeyGroupSelection(c)
		}
		return key, nil
	}

	path := strings.TrimRight(c.Request.URL.Path, "/")
	catalog := c.Request.Method == http.MethodGet && (strings.HasSuffix(path, "/models") || strings.Contains(path, "/models/") || strings.HasSuffix(path, "/usage") || path == "/v1/sub2api/billing")
	if catalog {
		return r.catalog(c, key)
	}
	model := strings.TrimSpace(c.Query("model"))
	body, frame := middleware.APIKeyGroupRequestBody(c)
	if staging {
		model = ""
	} else if frame {
		model = requestmodel.FromBodyForRoute(path, "application/json", body)
	} else if c.Request.Method != http.MethodGet && c.Request.Body != nil {
		var err error
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			return nil, groupBodyReadError(c, err)
		}
		requestmodel.ResetRequestBody(c.Request, body)
		model = requestmodel.FromBodyForRoute(path, c.GetHeader("Content-Type"), body)
	}
	if strings.Contains(path, "/v1beta/models/") {
		model = compositeGeminiModelFromParams(c)
	}
	if pinnedModel := c.GetString("api_key_resource_model"); model == "" && pinnedModel != "" {
		model = pinnedModel
	}
	if model == "" && strings.HasSuffix(path, "/realtime") {
		model = "grok-voice-latest"
	}
	deferred := c.Request.Method == http.MethodGet && strings.HasSuffix(path, "/responses") && !frame
	if deferred {
		middleware.DeferAPIKeyGroupSelection(c)
		model = "" // Query hints cannot override the first response.create frame.
	}
	if !deferred {
		// Admission may return before the provider handler can record these
		// fields. Keep the client's model, before any per-group mapping.
		stream := frame || gjson.GetBytes(body, "stream").Bool() || strings.HasSuffix(path, ":streamGenerateContent")
		handler.SetOpsRequestContext(c, model, stream)
	}
	if !deferred && !deleteStaged && (r.cfg == nil || r.cfg.RunMode != config.RunModeSimple) {
		if key.IsExpired() || key.Status == service.StatusAPIKeyExpired {
			return nil, groupRoutingError(403, "API_KEY_EXPIRED", "API key 已过期")
		}
		if key.IsQuotaExhausted() || key.Status == service.StatusAPIKeyQuotaExhausted {
			return nil, groupRoutingError(429, "API_KEY_QUOTA_EXHAUSTED", "API key 额度已用完")
		}
		if r.subscriptions != nil {
			if err := r.subscriptions.CheckAccountDebt(c.Request.Context(), key.UserID); err != nil {
				status, code := 503, "BILLING_SERVICE_ERROR"
				if errors.Is(err, service.ErrAccountUsageDebt) {
					status, code = 403, "ACCOUNT_USAGE_DEBT"
				}
				return nil, groupRoutingError(status, code, err.Error())
			}
		}
	}
	var modelCandidates []string
	if !staging {
		modelCandidates = append(modelCandidates, model)
	}
	if pinnedModel := c.GetString("api_key_resource_model"); pinnedModel != "" {
		modelCandidates = append(modelCandidates, pinnedModel)
	}
	if len(body) > 0 {
		modelCandidates = append(modelCandidates, requestmodel.FromBodyCandidates(path, c.GetHeader("Content-Type"), body)...)
	}
	// A WebSocket handshake has no authoritative model. The first frame repeats
	// this resolution with a fresh key and must pass its model policy before probing.
	if !deferred {
		for _, requested := range modelCandidates {
			if !key.AllowsModel(requested) {
				return nil, groupRoutingError(404, "MODEL_NOT_ALLOWED", fmt.Sprintf("Model %q is not allowed for this API key", requested))
			}
		}
	}
	forcedPlatform, _ := middleware.GetForcePlatformFromContext(c)
	pinnedID := c.GetInt64("api_key_pinned_group_id")
	reasons := make([]string, 0, len(key.GroupIDs))
	var groupRPMError error
	modelGroupCandidates := 0
	modelDeniedGroups, subscriptionDeniedGroups := 0, 0
	modelUnavailableGroups := 0
	var modelDiagnosis service.ModelAvailabilityDiagnosis
	for _, id := range key.ConfiguredGroupIDs() {
		if pinnedID > 0 && id != pinnedID {
			continue
		}
		modelGroupAllowed := true
		if !deferred {
			for _, requested := range modelCandidates {
				if !key.AllowsModelInGroup(requested, id) {
					modelGroupAllowed = false
					break
				}
			}
		}
		if !modelGroupAllowed {
			continue // Never probe, admit or charge an unchecked group.
		}
		modelGroupCandidates++
		var group *service.Group
		for _, g := range key.Groups {
			if g != nil && g.ID == id {
				group = g
				break
			}
		}
		if group == nil && key.Group != nil && key.Group.ID == id {
			group = key.Group
		}
		if group == nil || !group.IsActive() {
			reasons = append(reasons, fmt.Sprintf("%d: group disabled or deleted", id))
			continue
		}
		modelAllowed := true
		for _, requested := range modelCandidates {
			if !group.ModelAllowlist.Allows(requested) {
				modelAllowed = false
				break
			}
		}
		if !modelAllowed {
			modelDeniedGroups++
			reasons = append(reasons, fmt.Sprintf("%d: model not allowed", id))
			continue
		}
		candidate := key.ForGroup(group)
		if key.User.IsEnterprise() && group.IsSubscriptionType() {
			reasons = append(reasons, fmt.Sprintf("%d: enterprise account cannot use subscription group", id))
			continue
		}
		if !group.IsSubscriptionType() && !candidate.User.CanBindGroup(id, group.IsExclusive) {
			reasons = append(reasons, fmt.Sprintf("%d: permission revoked", id))
			continue
		}
		candidateCtx := context.WithValue(service.WithoutCompositeRouteContext(c.Request.Context()), ctxkey.Group, group)
		candidateCtx = service.WithAPIKeySelectedGroup(candidateCtx, id)
		if staging {
			if group.Platform != service.PlatformOpenAI && group.Platform != service.PlatformComposite {
				continue
			}
			// Deletion is owner-checked by the store even after credit runs out.
			if deleteStaged {
				return candidate, nil
			}
			if r.handlers == nil || r.handlers.OpenAIGateway == nil || !r.handlers.OpenAIGateway.IsVideoReadBridgeEnabledForAPIKey(candidateCtx, candidate) {
				continue
			}
		}
		if requestmodel.IsGeminiCachedContentsRoute(path) && group.Platform != service.PlatformGemini {
			reasons = append(reasons, fmt.Sprintf("%d: explicit caching requires a Gemini group", id))
			continue
		}
		platform := group.Platform
		if forcedPlatform != "" {
			if group.Platform != forcedPlatform {
				reasons = append(reasons, fmt.Sprintf("%d: endpoint platform mismatch", id))
				continue
			}
			platform = forcedPlatform
		}
		var poolPlatforms []string
		if platform == service.PlatformComposite && model != "" {
			decision, err := r.composite.Resolve(candidateCtx, id, model, compositeRouteEndpointForPath(path))
			if err != nil {
				return nil, groupRoutingError(503, "GROUP_ROUTING_UNAVAILABLE", "Failed to resolve group model route")
			}
			if !decision.Matched {
				reasons = append(reasons, fmt.Sprintf("%d: model route not resolved", id))
				continue
			}
			var supported bool
			if decision, supported = compositeDecisionForGroupProbe(c, decision, body); !supported {
				reasons = append(reasons, fmt.Sprintf("%d: incompatible API endpoint", id))
				continue
			}
			platform = decision.TargetPlatform
			poolPlatforms = decision.CandidatePlatforms
			candidateCtx = service.WithCompositeRouteDecision(candidateCtx, decision)
		}
		if deferred && platform == service.PlatformComposite {
			platform = service.PlatformOpenAI
		}
		if len(poolPlatforms) == 0 && !apiKeyGroupSupportsPath(platform, path, c.Request.Method) {
			reasons = append(reasons, fmt.Sprintf("%d: incompatible API endpoint", id))
			continue
		}
		if deferred {
			return candidate, nil
		}
		if group.ClaudeCodeOnly && forcedPlatform == "" {
			var payload map[string]any
			_ = json.Unmarshal(body, &payload)
			if !service.NewClaudeCodeValidator().Validate(c.Request, payload) {
				reasons = append(reasons, fmt.Sprintf("%d: Claude Code client required", id))
				continue
			}
			candidateCtx = service.SetClaudeCodeClient(candidateCtx, true)
		}
		sub, err := r.admit(candidateCtx, candidate)
		if err != nil {
			if errors.Is(err, service.ErrBillingServiceUnavailable) {
				return nil, groupRoutingError(503, "BILLING_SERVICE_ERROR", err.Error())
			}
			if service.IsSubscriptionAccessDenied(err) {
				subscriptionDeniedGroups++
			}
			reasons = append(reasons, fmt.Sprintf("%d: %s", id, err.Error()))
			continue
		}
		if staging {
			// Staging is local and must not consume an inference probe or RPM.
			c.Request = c.Request.WithContext(candidateCtx)
			c.Set(string(middleware.ContextKeySubscription), sub)
			return candidate, nil
		}
		probeModel := model
		if mapped, ok := service.ResolvedUpstreamModelFromContext(candidateCtx); ok && mapped != "" {
			probeModel = mapped
		}
		// A stored Gemini response can be replayed only by the Gemini adapter.
		// Exclude mixed-scheduling Antigravity capacity from this group's probe.
		strictPlatform := forcedPlatform != "" || c.GetString(handler.ResponsesContinuationPlatformKey) == service.PlatformGemini
		req := service.APIKeyGroupRequest{Model: probeModel, Platform: platform, Path: path, WebSocket: c.Request.Method == http.MethodGet && strings.HasSuffix(path, "/responses"), ForcePlatform: strictPlatform, BoundAccountID: c.GetInt64("api_key_cached_content_account_id")}
		prober := r.prober
		if strings.Contains(path, "/images/batches") && r.handlers != nil && r.handlers.BatchImage != nil {
			prober = r.handlers.BatchImage
		}
		if prober == nil {
			return nil, groupRoutingError(503, "GROUP_ROUTING_UNAVAILABLE", "Group routing is unavailable")
		}
		available, global, err := probeAPIKeyGroupPlatforms(prober, candidateCtx, candidate, req, poolPlatforms, c, body)
		if global {
			return nil, groupRoutingError(infraerrors.Code(err), infraerrors.Reason(err), infraerrors.Message(err))
		}
		if errors.Is(err, service.ErrGroupRPMExceeded) {
			// This candidate supports the request but is locally rate limited.
			// Try the remaining groups before returning the business limit.
			groupRPMError = err
			continue
		}
		var unavailable *service.APIKeyGroupModelUnavailableError
		if errors.As(err, &unavailable) {
			modelUnavailableGroups++
			modelDiagnosis.HasRetiredSubscriptionModel = modelDiagnosis.HasRetiredSubscriptionModel || unavailable.Diagnosis.HasRetiredSubscriptionModel
			continue
		}
		if err != nil {
			return nil, groupRoutingError(503, "GROUP_ROUTING_UNAVAILABLE", err.Error())
		}
		if !available {
			reasons = append(reasons, fmt.Sprintf("%d: no available account supporting this model and endpoint", id))
			continue
		}
		c.Request = c.Request.WithContext(candidateCtx)
		if sub != nil {
			c.Set(string(middleware.ContextKeySubscription), sub)
		} else {
			c.Set(string(middleware.ContextKeySubscription), nil)
		}
		return candidate, nil
	}
	if groupRPMError != nil {
		return nil, groupRoutingError(infraerrors.Code(groupRPMError), infraerrors.Reason(groupRPMError), infraerrors.Message(groupRPMError))
	}
	if modelGroupCandidates == 0 && !deferred {
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		middleware.MarkIngressRejected(c, middleware.IngressRejectModelNotAllowed)
		return nil, groupRoutingError(404, "MODEL_NOT_ALLOWED", "No selected group is allowed for this model; review the key's model groups or start a new session")
	}
	// Only aggregate a terminal denial. An expired earlier candidate must not
	// suppress a later successful request or an actual capacity/technical failure.
	if !deferred && modelGroupCandidates > 0 {
		if modelDeniedGroups == modelGroupCandidates {
			service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
			middleware.MarkIngressRejected(c, middleware.IngressRejectModelNotAllowed)
			return nil, groupRoutingError(403, "MODEL_NOT_ALLOWED", "No selected group allows this model")
		}
		if subscriptionDeniedGroups > 0 && modelDeniedGroups+subscriptionDeniedGroups == modelGroupCandidates {
			middleware.MarkIngressRejected(c, middleware.IngressRejectSubscriptionUnavailable)
			return nil, groupRoutingError(403, "SUBSCRIPTION_NOT_FOUND", "No active subscription found for a group supporting this model")
		}
	}

	if modelUnavailableGroups > 0 && modelUnavailableGroups+modelDeniedGroups == modelGroupCandidates {
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		middleware.MarkIngressRejected(c, middleware.IngressRejectModelNotAllowed)
		return nil, groupRoutingError(404, "model_not_found", modelDiagnosis.ModelNotFoundMessage(model))
	}

	if staging {
		return nil, groupRoutingError(http.StatusNotFound, "not_found_error", "Files API is not enabled")
	}
	code := "NO_AVAILABLE_GROUP"
	if pinnedID > 0 {
		code = "SESSION_GROUP_UNAVAILABLE"
	}
	return nil, groupRoutingError(503, code, "No selected group can serve this request: "+strings.Join(reasons, "; "))
}

func compositeDecisionForGroupProbe(c *gin.Context, decision service.CompositeRouteDecision, body []byte) (service.CompositeRouteDecision, bool) {
	path := strings.TrimRight(c.Request.URL.Path, "/")
	switch {
	case c.Request.Method == http.MethodGet && strings.HasSuffix(path, "/responses"):
		return handler.NarrowCompositeResponsesWebSocketDecision(decision)
	case strings.Contains(path, "/v1beta/"):
		return narrowCompositeDecisionForGeminiEndpoint(decision)
	case strings.Contains(path, "/responses") && strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String()) != "":
		return narrowCompositeResponsesContinuation(c, decision)
	case isCompositePoolResponsesCompact(c, decision, body), isCompositePoolResponsesInputTokens(c, decision):
		decision.CandidatePlatforms = openAICompatibleCandidatePlatforms(decision.CandidatePlatforms)
		return decision, len(decision.CandidatePlatforms) > 0
	}
	// The text gateways dispatch pools by account. Other endpoints with a
	// concrete platform gate (images, embeddings, voice, etc.) need a target.
	return decision, len(decision.CandidatePlatforms) == 0 || apiKeyGroupSupportsPath(service.PlatformComposite, path, c.Request.Method)
}

func probeAPIKeyGroupPlatforms(prober apiKeyGroupProber, ctx context.Context, key *service.APIKey, req service.APIKeyGroupRequest, platforms []string, c *gin.Context, body []byte) (bool, bool, error) {
	if len(platforms) == 0 {
		return prober.ProbeAPIKeyGroup(ctx, key, req, c, body)
	}
	req.GenericCompositePool = !isCompositeOpenAIFamilyPool(platforms)
	probed, unsupported := 0, 0
	var diagnosis service.ModelAvailabilityDiagnosis
	for _, platform := range platforms {
		if !apiKeyGroupSupportsPath(platform, req.Path, c.Request.Method) {
			continue
		}
		probed++
		req.Platform = platform
		available, global, err := prober.ProbeAPIKeyGroup(ctx, key, req, c, body)
		var unavailable *service.APIKeyGroupModelUnavailableError
		if !global && errors.As(err, &unavailable) {
			unsupported++
			diagnosis.HasRetiredSubscriptionModel = diagnosis.HasRetiredSubscriptionModel || unavailable.Diagnosis.HasRetiredSubscriptionModel
			continue
		}
		if global || available || err != nil {
			return available, global, err
		}
	}
	if probed > 0 && unsupported == probed {
		diagnosis.HasAccountsInPool = true
		return false, false, &service.APIKeyGroupModelUnavailableError{Diagnosis: diagnosis}
	}
	return false, false, nil
}

func (r *apiKeyGroupRouting) admit(ctx context.Context, key *service.APIKey) (*service.UserSubscription, error) {
	if key.User.IsEnterprise() && (key.Group == nil || key.Group.IsSubscriptionType()) {
		return nil, service.ErrEnterpriseFeature
	}
	if r.cfg != nil && r.cfg.RunMode == config.RunModeSimple {
		return nil, nil
	}
	if key.User.Balance < 0 {
		return nil, service.ErrAccountUsageDebt
	}
	if key.Group == nil || !key.Group.IsSubscriptionType() {
		if key.User.Balance <= 0 {
			if shared, ok := r.subscriptions.(interface {
				SharedCreditAvailable(context.Context, *service.Group) (bool, error)
			}); ok && key.User.Balance >= 0 {
				available, err := shared.SharedCreditAvailable(ctx, key.Group)
				if err != nil {
					return nil, err
				}
				if available {
					return nil, nil
				}
			}
			return nil, errors.New("insufficient account balance")
		}
		return nil, nil
	}
	if r.subscriptions == nil {
		return nil, service.ErrBillingServiceUnavailable
	}
	sub, err := r.subscriptions.GetActiveSubscription(ctx, key.UserID, key.Group.ID)
	if err != nil {
		if !service.IsSubscriptionAccessDenied(err) {
			return nil, service.ErrBillingServiceUnavailable.WithCause(err)
		}
		return nil, err
	}
	validate := r.subscriptions.ValidateAndCheckLimits
	if shared, ok := r.subscriptions.(interface {
		ValidateAndCheckLimitsWithShared(context.Context, *service.UserSubscription, *service.Group) (bool, error)
	}); ok {
		validate = func(s *service.UserSubscription, g *service.Group) (bool, error) {
			return shared.ValidateAndCheckLimitsWithShared(ctx, s, g)
		}
	}
	maintenance, err := validate(sub, key.Group)
	if maintenance {
		sub, err = r.subscriptions.EnsureWindowMaintenance(ctx, sub)
		if err != nil {
			return nil, service.ErrBillingServiceUnavailable
		}
		_, err = validate(sub, key.Group)
	}
	return sub, err
}

func (r *apiKeyGroupRouting) catalog(c *gin.Context, key *service.APIKey) (*service.APIKey, error) {
	// Binding eligibility ignores temporarily exhausted month-card quotas.
	available, err := r.keys.GetAvailableGroups(c.Request.Context(), key.UserID)
	if err != nil {
		return nil, groupRoutingError(503, "GROUP_ROUTING_UNAVAILABLE", "Failed to load group permissions")
	}
	allowed := make(map[int64]*service.Group, len(available))
	for i := range available {
		allowed[available[i].ID] = &available[i]
	}
	copyKey := *key
	copyKey.Groups = make([]*service.Group, 0)
	forced, _ := middleware.GetForcePlatformFromContext(c)
	for _, id := range key.ConfiguredGroupIDs() {
		g := allowed[id]
		if g == nil || forced != "" && g.Platform != forced {
			continue
		}
		if strings.Contains(c.Request.URL.Path, "/v1beta/") && g.Platform != service.PlatformGemini && g.Platform != service.PlatformAntigravity && g.Platform != service.PlatformComposite {
			continue
		}
		copyKey.Groups = append(copyKey.Groups, g)
	}
	if len(copyKey.Groups) > 0 {
		copyKey = *copyKey.ForGroup(copyKey.Groups[0])
	}
	middleware.SetAPIKeyGroupCatalog(c)
	return &copyKey, nil
}

func apiKeyGroupSupportsPath(platform, path, method string) bool {
	// System One is a separate native protocol. Reject incompatible candidate
	// groups before probing so an earlier group cannot hide a later match.
	if strings.HasSuffix(path, "/systemone") {
		return platform == service.PlatformTypeSafe
	}
	if platform == service.PlatformTypeSafe {
		return false
	}
	if requestmodel.IsGeminiCachedContentsRoute(path) {
		return platform == service.PlatformGemini
	}
	if strings.Contains(path, "/v1beta/") {
		return platform == service.PlatformGemini || platform == service.PlatformAntigravity
	}
	switch {
	case strings.Contains(path, "/contents/generations/tasks"), strings.Contains(path, "/live"), strings.Contains(path, "/realtime/calls"), strings.Contains(path, "/alpha/search"), strings.Contains(path, "/embeddings"):
		return platform == service.PlatformOpenAI
	case strings.Contains(path, "/videos"), strings.HasSuffix(path, "/realtime"), strings.Contains(path, "/custom-voices"), strings.HasSuffix(path, "/tts"), strings.HasSuffix(path, "/stt"), strings.HasSuffix(path, "/web_search"), strings.HasSuffix(path, "/x_search"):
		return platform == service.PlatformGrok
	case strings.Contains(path, "/images/batches"):
		return platform == service.PlatformGemini
	case strings.Contains(path, "/images/"):
		return platform == service.PlatformOpenAI || platform == service.PlatformGrok
	case method == http.MethodGet && strings.HasSuffix(path, "/responses"):
		return platform == service.PlatformOpenAI || platform == service.PlatformGrok
	default:
		return true
	}
}

// Cache listings are owner reads across currently bound Gemini groups. They do
// not schedule accounts or require remaining credit/subscription entitlement.
func (r *apiKeyGroupRouting) geminiCacheCatalog(c *gin.Context, key *service.APIKey) (*service.APIKey, error) {
	selected := *key
	selected.Groups = nil
	for _, id := range key.ConfiguredGroupIDs() {
		var group *service.Group
		for _, candidate := range key.Groups {
			if candidate != nil && candidate.ID == id {
				group = candidate
				break
			}
		}
		if group == nil && key.Group != nil && key.Group.ID == id {
			group = key.Group
		}
		if group != nil && group.Platform == service.PlatformGemini {
			selected.Groups = append(selected.Groups, group)
		}
	}
	if len(selected.Groups) == 0 {
		return nil, groupRoutingError(400, "CACHE_GROUP_UNAVAILABLE", "No selected Gemini group supports explicit context caching")
	}
	middleware.SetAPIKeyGroupCatalog(c)
	return selected.ForGroup(selected.Groups[0]), nil
}
