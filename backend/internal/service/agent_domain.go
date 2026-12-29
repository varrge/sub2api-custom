package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	// SettingKeyAgentDomainTarget 是代理域名要解析到的主站地址（IP 或域名），为空时用主站前端域名。
	SettingKeyAgentDomainTarget = "agent_domain_target"

	agentDomainTXTPrefix  = "_sub2api."
	agentDomainTXTValue   = "sub2api-verify="
	agentDomainDNSTimeout = 5 * time.Second
)

// AgentDomainBinding 是代理的域名绑定状态。验证通过前旧域名继续生效。
type AgentDomainBinding struct {
	Domain        string `json:"domain"`
	PendingDomain string `json:"pending_domain"`
	Token         string `json:"-"`
	TXTName       string `json:"txt_name"`
	TXTValue      string `json:"txt_value"`
	Target        string `json:"target"`
	TargetType    string `json:"target_type"` // A / AAAA / CNAME
}

// AgentDomainCheck 是一次 DNS 检测的结果。
// Pointed 只是提示，不影响绑定：域名套了 CDN 时解析结果本来就不是主站的 IP。
type AgentDomainCheck struct {
	AgentDomainBinding
	TXTVerified bool     `json:"txt_verified"`
	Pointed     bool     `json:"pointed"`
	ResolvedIPs []string `json:"resolved_ips"`
}

// agentDNSResolver 由 *net.Resolver 实现，测试里可替换。
type agentDNSResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

func (s *AgentService) GetDomainBinding(ctx context.Context, userID int64) (*AgentDomainBinding, error) {
	if err := s.requireAgent(ctx, userID); err != nil {
		return nil, err
	}
	return s.loadDomainBinding(ctx, userID)
}

func (s *AgentService) loadDomainBinding(ctx context.Context, userID int64) (*AgentDomainBinding, error) {
	binding, err := s.repo.DomainBinding(ctx, userID)
	if err != nil {
		return nil, err
	}
	if binding.PendingDomain != "" {
		binding.TXTName = agentDomainTXTPrefix + binding.PendingDomain
		binding.TXTValue = agentDomainTXTValue + binding.Token
	}
	binding.Target = s.settingService.GetAgentDomainTarget(ctx)
	binding.TargetType = agentDomainRecordType(binding.Target)
	return &binding, nil
}

// RequestDomain 登记代理想绑定的域名，等 DNS 验证通过才生效。空字符串表示放弃正在验证的域名。
func (s *AgentService) RequestDomain(ctx context.Context, userID int64, raw string) (*AgentDomainBinding, error) {
	if err := s.requireActiveAgent(ctx, userID); err != nil {
		return nil, err
	}
	domain, err := normalizeAgentDomain(raw)
	if err != nil {
		return nil, err
	}
	// 自助绑定靠 DNS 证明所有权，DNS 管不到端口；带端口的地址只能由管理员在后台设置
	if strings.Contains(domain, ":") {
		return nil, ErrAgentDomainPortUnsupported
	}
	if domain != "" {
		inUse, err := s.repo.DomainInUse(ctx, domain)
		if err != nil {
			return nil, err
		}
		if inUse {
			return nil, ErrAgentDomainTaken
		}
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil, fmt.Errorf("generate agent domain token: %w", err)
	}
	if err := s.repo.SetPendingDomain(ctx, userID, domain, hex.EncodeToString(token)); err != nil {
		return nil, err
	}
	return s.loadDomainBinding(ctx, userID)
}

// CheckDomain 查询 DNS：TXT 记录对得上就让待绑定域名生效，并报告域名有没有指向主站。
// 没有待绑定域名时，只检查已生效域名的指向。
func (s *AgentService) CheckDomain(ctx context.Context, userID int64) (*AgentDomainCheck, error) {
	if err := s.requireActiveAgent(ctx, userID); err != nil {
		return nil, err
	}
	binding, err := s.loadDomainBinding(ctx, userID)
	if err != nil {
		return nil, err
	}
	domain := binding.PendingDomain
	check := &AgentDomainCheck{}
	if domain == "" {
		if domain = binding.Domain; domain == "" {
			return nil, ErrAgentDomainInvalid
		}
		check.TXTVerified = true
	} else {
		if check.TXTVerified, err = s.lookupDomainTXT(ctx, binding.TXTName, binding.TXTValue); err != nil {
			return nil, err
		}
		if check.TXTVerified {
			if err := s.repo.ActivateDomain(ctx, userID, domain); err != nil {
				return nil, err
			}
			binding.Domain, binding.PendingDomain = domain, ""
		}
	}
	check.AgentDomainBinding = *binding
	check.ResolvedIPs = s.lookupDomainIPs(ctx, domain)
	targetIPs := s.lookupDomainIPs(ctx, binding.Target)
	check.Pointed = slices.ContainsFunc(check.ResolvedIPs, func(ip string) bool {
		return slices.Contains(targetIPs, ip)
	})
	return check, nil
}

func (s *AgentService) lookupDomainTXT(ctx context.Context, name, want string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, agentDomainDNSTimeout)
	defer cancel()
	values, err := s.dns.LookupTXT(ctx, name)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return false, nil
		}
		return false, ErrAgentDNSUnavailable.WithCause(err)
	}
	return slices.ContainsFunc(values, func(v string) bool { return strings.TrimSpace(v) == want }), nil
}

// lookupDomainIPs 查不到就返回空列表：指向只作提示，不值得让整个检测失败。
func (s *AgentService) lookupDomainIPs(ctx context.Context, host string) []string {
	ips := []string{}
	if host == "" {
		return ips
	}
	ctx, cancel := context.WithTimeout(ctx, agentDomainDNSTimeout)
	defer cancel()
	// 传入 IP 时 LookupHost 原样返回
	if found, err := s.dns.LookupHost(ctx, strings.TrimSuffix(host, ".")); err == nil {
		ips = append(ips, found...)
	}
	return ips
}

// IsAgentDomain 供反向代理判断要不要给某个域名自动申请证书。
// 停用的代理也算：老客户的程序还在用这个域名调接口，证书不能断。
func (s *AgentService) IsAgentDomain(ctx context.Context, raw string) (bool, error) {
	domain, err := normalizeAgentDomain(raw)
	if err != nil || domain == "" {
		return false, nil
	}
	return s.repo.DomainInUse(ctx, domain)
}

func (s *AgentService) AdminGetDomainTarget(ctx context.Context) string {
	return s.settingService.GetAgentDomainTarget(ctx)
}

func (s *AgentService) AdminSetDomainTarget(ctx context.Context, raw string) error {
	return s.settingService.SetAgentDomainTarget(ctx, raw)
}

func agentDomainRecordType(target string) string {
	ip := net.ParseIP(target)
	switch {
	case target == "":
		return ""
	case ip == nil:
		return "CNAME"
	case ip.To4() != nil:
		return "A"
	default:
		return "AAAA"
	}
}

func (s *SettingService) GetAgentDomainTarget(ctx context.Context) string {
	if value, err := s.settingRepo.GetValue(ctx, SettingKeyAgentDomainTarget); err == nil && value != "" {
		return value
	}
	frontend, err := url.Parse(s.GetFrontendURL(ctx))
	if err != nil {
		return ""
	}
	return strings.ToLower(frontend.Hostname())
}

// SetAgentDomainTarget 传空字符串时恢复成主站前端域名。
func (s *SettingService) SetAgentDomainTarget(ctx context.Context, raw string) error {
	target := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if target != "" && net.ParseIP(target) == nil {
		if strings.Contains(target, ":") || len(target) > agentDomainMaxLength || !agentDomainPattern.MatchString(target) {
			return ErrAgentDomainTargetInvalid
		}
	}
	if err := s.settingRepo.Set(ctx, SettingKeyAgentDomainTarget, target); err != nil {
		return fmt.Errorf("save agent domain target: %w", err)
	}
	return nil
}
