package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	agentSettlementInterval = 5 * time.Minute
	agentSettlementTimeout  = 2 * time.Minute
)

// AgentSettlementService 定时把代理客户的用量和套餐订单算成差价并记入账本。
// 它只读 usage_logs 和 payment_orders，不在转发和支付链路上，慢了或停了都不影响请求，恢复后会自动补算。
type AgentSettlementService struct {
	repo       AgentRepository
	creditRate func(context.Context) (float64, error)
	interval   time.Duration
	stopCh     chan struct{}
	startOnce  sync.Once
	stopOnce   sync.Once
	wg         sync.WaitGroup
}

// NewAgentSettlementService 的 creditRate 返回客户每实付 1 元折合的平台额度。
func NewAgentSettlementService(repo AgentRepository, creditRate func(context.Context) (float64, error), interval time.Duration) *AgentSettlementService {
	return &AgentSettlementService{repo: repo, creditRate: creditRate, interval: interval, stopCh: make(chan struct{})}
}

// ProvideAgentSettlementService 创建并启动代理结算任务。
// 套餐金额按余额充值倍率折算：客户拿同样的钱去充值能到账多少额度，就算多少销售额。
func ProvideAgentSettlementService(repo AgentRepository, paymentConfig *PaymentConfigService) *AgentSettlementService {
	creditRate := func(ctx context.Context) (float64, error) {
		cfg, err := paymentConfig.GetPaymentConfig(ctx)
		if err != nil {
			return 0, err
		}
		return cfg.BalanceRechargeMultiplier, nil
	}
	svc := NewAgentSettlementService(repo, creditRate, agentSettlementInterval)
	svc.Start()
	return svc
}

func (s *AgentSettlementService) Start() {
	if s == nil || s.repo == nil || s.interval <= 0 {
		return
	}
	s.startOnce.Do(func() {
		s.wg.Add(1)
		go s.run()
	})
}

func (s *AgentSettlementService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() { close(s.stopCh) })
	s.wg.Wait()
}

func (s *AgentSettlementService) run() {
	defer s.wg.Done()

	// 停机时取消正在执行的 SQL；整个结算是一个事务，中断不会留下半截账
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		s.runOnce(ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func (s *AgentSettlementService) runOnce(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, agentSettlementTimeout)
	defer cancel()

	start := time.Now()
	result, err := s.settle(ctx)
	if err != nil {
		if parent.Err() == nil {
			slog.Error("[AgentSettlement] 结算失败，下个周期重试", "error", err)
		}
		return
	}
	if result.LedgerEntries > 0 {
		slog.Info("[AgentSettlement] 结算完成",
			"usage_rows", result.UsageRows, "ledger_entries", result.LedgerEntries, "duration", time.Since(start))
	}
}

func (s *AgentSettlementService) settle(ctx context.Context) (AgentSettleResult, error) {
	creditRate, err := s.creditRate(ctx)
	if err != nil {
		return AgentSettleResult{}, err
	}
	return s.repo.Settle(ctx, timezone.Today(), creditRate)
}
