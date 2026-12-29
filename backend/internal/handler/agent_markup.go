package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 代理的客户看到的分组倍率要和实际扣费一致，也不能看到主站原价。
// 用户侧接口返回 Key、用量记录时都要经过这里，管理端接口保持主站倍率。

func customerAPIKey(ctx context.Context, apiKeyService *service.APIKeyService, key *service.APIKey, acceptLanguage string) *dto.APIKey {
	if key == nil {
		return nil
	}
	return dto.APIKeyFromService(priceKeyGroups(apiKeyService.AgentMarkups(ctx, key.UserID), key)).Localized(acceptLanguage)
}

// Key 和它的分组切片都可能来自鉴权缓存，只在独立副本上改写展示价格。
func priceKeyGroups(markups service.AgentMarkups, key *service.APIKey) *service.APIKey {
	if key == nil {
		return nil
	}
	priced := *key
	priced.Group = markups.PriceGroup(key.Group)
	if len(key.Groups) > 0 {
		priced.Groups = make([]*service.Group, len(key.Groups))
		for i, group := range key.Groups {
			priced.Groups[i] = markups.PriceGroup(group)
		}
	}
	return &priced
}

func customerUsageLog(ctx context.Context, apiKeyService *service.APIKeyService, record *service.UsageLog, acceptLanguage string) *dto.UsageLog {
	if record == nil {
		return nil
	}
	markups := apiKeyService.AgentMarkups(ctx, record.UserID)
	priced := *record
	priced.Group = markups.PriceGroup(record.Group)
	priced.APIKey = priceKeyGroups(markups, record.APIKey)
	return dto.UsageLogFromService(&priced).Localized(acceptLanguage)
}
