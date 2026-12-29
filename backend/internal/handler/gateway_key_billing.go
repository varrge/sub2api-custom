package handler

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const keyBillingInfoSchemaVersion = 1

type keyBillingInfoResponse struct {
	*service.BillingGroupInfo
	Object                  string    `json:"object"`
	SchemaVersion           int       `json:"schema_version"`
	BillingScope            string    `json:"billing_scope"`
	GroupRateMultiplier     float64   `json:"group_rate_multiplier"`
	UserRateMultiplier      *float64  `json:"user_rate_multiplier,omitempty"`
	ResolvedRateMultiplier  float64   `json:"resolved_rate_multiplier"`
	PeakRateEnabled         bool      `json:"peak_rate_enabled"`
	PeakStart               *string   `json:"peak_start,omitempty"`
	PeakEnd                 *string   `json:"peak_end,omitempty"`
	PeakRateMultiplier      *float64  `json:"peak_rate_multiplier,omitempty"`
	AppliedPeakMultiplier   *float64  `json:"applied_peak_multiplier,omitempty"`
	EffectiveRateMultiplier float64   `json:"effective_rate_multiplier"`
	Timezone                *string   `json:"timezone,omitempty"`
	ObservedAt              time.Time `json:"observed_at"`
}

// KeyBillingInfo returns the token billing multiplier effective for the authenticated API key.
// GET /v1/sub2api/billing (include=group also returns the group's display name and description).
func (h *GatewayHandler) KeyBillingInfo(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Billing information is not supported in simple mode")
		return
	}
	if apiKey.MultiGroupEnabled || len(apiKey.GroupIDs) > 1 {
		now := timezone.Now()
		markups := h.apiKeyService.AgentMarkups(c.Request.Context(), apiKey.UserID)
		groups := make([]gin.H, 0, len(apiKey.Groups))
		for _, group := range apiKey.Groups {
			selected := apiKey.ForGroup(group)
			rate, available := h.resolveKeyBillingRate(c, selected, now)
			if !available {
				h.errorResponse(c, 503, "api_error", "Billing information is unavailable")
				return
			}
			selected.Group = markups.PriceGroup(group)
			rate = markups.PriceRate(rate, group.ID, group.SubscriptionType)
			groups = append(groups, gin.H{"group_id": group.ID, "name": group.Name, "platform": group.Platform, "subscription_type": group.SubscriptionType, "billing": h.buildKeyBillingInfo(c, selected, rate, now)})
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"object": "sub2api.key_billing", "schema_version": 2, "billing_scope": "selected_group", "groups": groups, "group_ids": apiKey.ConfiguredGroupIDs(), "key_limits_scope": "all_groups", "observed_at": now.UTC()})
		return
	}
	if apiKey.GroupID == nil {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "API key is not assigned to a group")
		return
	}
	if apiKey.Group == nil {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	now := timezone.Now()
	resolvedRate, ok := h.resolveKeyBillingRate(c, apiKey, now)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	markups := h.apiKeyService.AgentMarkups(c.Request.Context(), apiKey.UserID)
	resolvedRate = markups.PriceRate(resolvedRate, *apiKey.GroupID, apiKey.Group.SubscriptionType)
	pricedKey := *apiKey
	pricedKey.Group = markups.PriceGroup(apiKey.Group)

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, h.buildKeyBillingInfo(c, &pricedKey, resolvedRate, now))
}

func (h *GatewayHandler) buildKeyBillingInfo(c *gin.Context, apiKey *service.APIKey, resolvedRate float64, now time.Time) keyBillingInfoResponse {
	info := buildKeyBillingInfo(apiKey, resolvedRate, now)
	if keyBillingIncludes(c, "group") {
		group, err := h.apiKeyService.GetBillingGroupInfo(c.Request.Context(), *apiKey.GroupID, c.GetHeader("Accept-Language"))
		if err != nil {
			slog.WarnContext(c.Request.Context(), "billing group display text unavailable", "group_id", *apiKey.GroupID, "error", err)
		} else {
			info.BillingGroupInfo = group
		}
	}
	return info
}

// keyBillingIncludes reports whether the caller asked for an optional response section.
// include is a comma-separated list and may be repeated, so a client can request several
// sections in one call (include=group,other or include=group&include=other); unknown sections
// are ignored. An exact-match comparison would stop returning the group as soon as a second
// section exists.
func keyBillingIncludes(c *gin.Context, section string) bool {
	for _, value := range c.QueryArray("include") {
		for _, item := range strings.Split(value, ",") {
			if strings.TrimSpace(item) == section {
				return true
			}
		}
	}
	return false
}

func (h *GatewayHandler) resolveKeyBillingRate(c *gin.Context, apiKey *service.APIKey, now time.Time) (float64, bool) {
	groupRate := apiKey.Group.BaseRateMultiplierAt(now)
	ctx := service.WithEnterprisePricing(c.Request.Context(), apiKey.User)
	switch apiKey.Group.Platform {
	case service.PlatformOpenAI, service.PlatformGrok:
		if h.openAIGatewayService == nil {
			return 0, false
		}
		return h.openAIGatewayService.ResolveUserGroupRateMultiplier(ctx, apiKey.UserID, *apiKey.GroupID, groupRate), true
	default:
		if h.gatewayService == nil {
			return 0, false
		}
		return h.gatewayService.ResolveUserGroupRateMultiplier(ctx, apiKey.UserID, *apiKey.GroupID, groupRate), true
	}
}

func buildKeyBillingInfo(apiKey *service.APIKey, resolvedRate float64, now time.Time) keyBillingInfoResponse {
	groupRate := apiKey.Group.BaseRateMultiplierAt(now)
	var userRate *float64
	if resolvedRate != groupRate {
		userRate = &resolvedRate
	}
	appliedPeak := apiKey.Group.PeakMultiplierAt(now)
	enterpriseRate := false
	if apiKey.User.IsEnterprise() {
		_, enterpriseRate = apiKey.User.EnterpriseGroupRates[apiKey.Group.ID]
		if enterpriseRate {
			appliedPeak = 1
		}
	}

	response := keyBillingInfoResponse{
		Object:                  "sub2api.key_billing",
		SchemaVersion:           keyBillingInfoSchemaVersion,
		BillingScope:            "token",
		GroupRateMultiplier:     groupRate,
		UserRateMultiplier:      userRate,
		ResolvedRateMultiplier:  resolvedRate,
		PeakRateEnabled:         apiKey.Group.PeakRateEnabled && !enterpriseRate,
		EffectiveRateMultiplier: resolvedRate * appliedPeak,
		ObservedAt:              now.UTC(),
	}
	if apiKey.Group.PeakRateEnabled && !enterpriseRate {
		response.PeakStart = &apiKey.Group.PeakStart
		response.PeakEnd = &apiKey.Group.PeakEnd
		response.PeakRateMultiplier = &apiKey.Group.PeakRateMultiplier
		response.AppliedPeakMultiplier = &appliedPeak
		tz := timezone.Location().String()
		response.Timezone = &tz
	}
	return response
}
