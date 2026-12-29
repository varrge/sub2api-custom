package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 代理的客户看到的分组倍率要和实际扣费一致，也不能看到主站原价。
// 用户侧接口返回 Key、用量记录时都要经过这里，管理端接口保持主站倍率。

func customerAPIKey(ctx context.Context, apiKeyService *service.APIKeyService, key *service.APIKey) *dto.APIKey {
	if key == nil {
		return nil
	}
	priced := *key
	priced.Group = apiKeyService.AgentMarkups(ctx, key.UserID).PriceGroup(key.Group)
	return dto.APIKeyFromService(&priced)
}

func customerUsageLog(ctx context.Context, apiKeyService *service.APIKeyService, record *service.UsageLog) *dto.UsageLog {
	if record == nil {
		return nil
	}
	markups := apiKeyService.AgentMarkups(ctx, record.UserID)
	priced := *record
	priced.Group = markups.PriceGroup(record.Group)
	if record.APIKey != nil {
		key := *record.APIKey
		key.Group = markups.PriceGroup(key.Group)
		priced.APIKey = &key
	}
	return dto.UsageLogFromService(&priced)
}
