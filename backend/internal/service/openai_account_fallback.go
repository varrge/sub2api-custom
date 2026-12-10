package service

import (
	"context"
	"errors"
)

func openAIAccountPoolExhausted(err error) bool {
	return errors.Is(err, ErrNoAvailableAccounts) || errors.Is(err, ErrNoAvailableCompactAccounts)
}

type openAIAccountAcquireOnlyKey struct{}

type openAIAccountPrefetchKey struct{}

type openAIAccountPrefetch struct {
	groupID int64
	buckets map[string][]Account
}

func takeOpenAIAccountPrefetch(ctx context.Context, groupID *int64, platform string) ([]Account, bool) {
	prefetch, _ := ctx.Value(openAIAccountPrefetchKey{}).(*openAIAccountPrefetch)
	if prefetch == nil || groupID == nil || prefetch.groupID != *groupID {
		return nil, false
	}
	// Each raw bucket is consumed once. Later pool and proxy retries reload it.
	accounts, ok := prefetch.buckets[platform]
	delete(prefetch.buckets, platform)
	return accounts, ok
}

func withOpenAIAccountAcquireOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, openAIAccountAcquireOnlyKey{}, true)
}

func openAIAccountAcquireOnly(ctx context.Context) bool {
	acquireOnly, _ := ctx.Value(openAIAccountAcquireOnlyKey{}).(bool)
	return acquireOnly
}

// Keep each pool's existing affinity and eligibility rules, but never let a
// fallback's sticky binding outrank an ordinary account with available capacity.
func (s *OpenAIGatewayService) selectOpenAIAccountPools(
	ctx context.Context, groupID *int64, platform string, excludedIDs map[int64]struct{},
	selectPool func(context.Context, map[int64]struct{}) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error),
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	if groupID == nil || accountFallbackPoolSet(ctx) {
		return selectPool(ctx, excludedIDs)
	}
	if err := ctx.Err(); err != nil {
		return nil, OpenAIAccountScheduleDecision{}, err
	}
	platforms := []string{NormalizeOpenAICompatiblePlatform(platform)}
	if openAICompositePoolActive(ctx) {
		platforms = CompositeCandidatePlatformsFromContext(ctx)
	}
	prefetch := &openAIAccountPrefetch{groupID: *groupID, buckets: make(map[string][]Account, len(platforms))}
	hasFallback := false
	for _, candidatePlatform := range platforms {
		if compositePoolPlatformDenied(ctx, candidatePlatform) {
			continue
		}
		accounts, err := s.loadSchedulableOpenAIAccounts(ctx, groupID, candidatePlatform)
		if err != nil {
			return nil, OpenAIAccountScheduleDecision{}, err
		}
		prefetch.buckets[candidatePlatform] = accounts
		if !hasFallback {
			for i := range accounts {
				if _, excluded := excludedIDs[accounts[i].ID]; !excluded && accounts[i].IsFallbackForGroup(groupID) {
					hasFallback = true
					break
				}
			}
		}
	}
	ctx = context.WithValue(ctx, openAIAccountPrefetchKey{}, prefetch)
	primaryCtx := withAccountFallbackPool(ctx, groupID, false)
	// Groups without backups retain their existing sticky wait behavior.
	if !hasFallback {
		return selectPool(primaryCtx, excludedIDs)
	}
	// Delay wait plans until both capacity probes finish, so an abandoned wait
	// cannot register a session on an account that will not serve this request.
	primary, primaryDecision, primaryErr := selectPool(withOpenAIAccountAcquireOnly(primaryCtx), excludedIDs)
	if !openAIAccountPoolExhausted(primaryErr) {
		return primary, primaryDecision, primaryErr
	}
	fallbackCtx := withAccountFallbackPool(ctx, groupID, true)
	fallback, fallbackDecision, fallbackErr := selectPool(withOpenAIAccountAcquireOnly(fallbackCtx), excludedIDs)
	if !openAIAccountPoolExhausted(fallbackErr) {
		return fallback, fallbackDecision, fallbackErr
	}
	primary, primaryDecision, primaryErr = selectPool(primaryCtx, excludedIDs)
	if !openAIAccountPoolExhausted(primaryErr) {
		return primary, primaryDecision, primaryErr
	}
	fallback, fallbackDecision, fallbackErr = selectPool(fallbackCtx, excludedIDs)
	if !openAIAccountPoolExhausted(fallbackErr) {
		return fallback, fallbackDecision, fallbackErr
	}
	return primary, primaryDecision, primaryErr
}
