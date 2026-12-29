//go:build unit

package service

import (
	"context"
	"math"
	"net"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type agentDomainRepoStub struct {
	agentRepoStub
	binding AgentDomainBinding
	inUse   map[string]bool
	markups []*float64
}

func (r *agentDomainRepoStub) DomainBinding(context.Context, int64) (AgentDomainBinding, error) {
	return r.binding, nil
}

func (r *agentDomainRepoStub) DomainInUse(_ context.Context, domain string) (bool, error) {
	return r.inUse[domain], nil
}

func (r *agentDomainRepoStub) SetPendingDomain(_ context.Context, _ int64, domain, newToken string) error {
	r.binding.PendingDomain = domain
	if r.binding.Token == "" {
		r.binding.Token = newToken
	}
	return nil
}

func (r *agentDomainRepoStub) ActivateDomain(_ context.Context, _ int64, domain string) error {
	if r.binding.PendingDomain != domain {
		return ErrAgentDomainNotPending
	}
	r.binding.Domain, r.binding.PendingDomain = domain, ""
	return nil
}

func (r *agentDomainRepoStub) SetMarkup(_ context.Context, _ int64, _ *int64, markup *float64) error {
	r.markups = append(r.markups, markup)
	return nil
}

type agentDNSStub struct {
	txt    map[string][]string
	hosts  map[string][]string
	txtErr error
}

func (d *agentDNSStub) LookupTXT(_ context.Context, name string) ([]string, error) {
	if d.txtErr != nil {
		return nil, d.txtErr
	}
	if values, ok := d.txt[name]; ok {
		return values, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (d *agentDNSStub) LookupHost(_ context.Context, host string) ([]string, error) {
	if net.ParseIP(host) != nil {
		return []string{host}, nil
	}
	if ips, ok := d.hosts[host]; ok {
		return ips, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func newAgentDomainServiceForTest(active bool) (*AgentService, *agentDomainRepoStub, *agentDNSStub, *paymentFulfillmentSettingRepoStub) {
	repo := &agentDomainRepoStub{agentRepoStub: agentRepoStub{agentID: 1, active: active}, inUse: map[string]bool{"taken.example.com": true}}
	settingRepo := &paymentFulfillmentSettingRepoStub{}
	cfg := &config.Config{}
	cfg.Server.FrontendURL = "https://Main.example.com/app"
	svc := NewAgentService(repo, nil, NewSettingService(settingRepo, cfg))
	dns := &agentDNSStub{txt: map[string][]string{}, hosts: map[string][]string{"main.example.com": {"203.0.113.1"}}}
	svc.dns = dns
	return svc, repo, dns, settingRepo
}

func TestAgentService_DomainBindingFlow(t *testing.T) {
	ctx := context.Background()
	svc, repo, dns, settingRepo := newAgentDomainServiceForTest(true)
	settingRepo.values = map[string]string{SettingKeyAgentDomainTarget: "main.example.com"}
	repo.binding.Domain = "old.example.com"

	binding, err := svc.RequestDomain(ctx, 1, " Shop.Example.com. ")
	require.NoError(t, err)
	require.Equal(t, "shop.example.com", binding.PendingDomain)
	require.Equal(t, "old.example.com", binding.Domain, "验证通过前旧域名继续生效")
	require.Equal(t, "_sub2api.shop.example.com", binding.TXTName)
	require.Regexp(t, `^sub2api-verify=[0-9a-f]{32}$`, binding.TXTValue)
	require.Equal(t, "CNAME", binding.TargetType)

	dns.txt["_sub2api.shop.example.com"] = []string{"v=spf1 -all", "sub2api-verify=someone-else"}
	check, err := svc.CheckDomain(ctx, 1)
	require.NoError(t, err)
	require.False(t, check.TXTVerified, "别人的验证码不算")
	require.False(t, check.Pointed)
	require.Equal(t, "old.example.com", check.Domain)

	dns.txt["_sub2api.shop.example.com"] = append(dns.txt["_sub2api.shop.example.com"], binding.TXTValue)
	check, err = svc.CheckDomain(ctx, 1)
	require.NoError(t, err)
	require.True(t, check.TXTVerified)
	require.False(t, check.Pointed, "所有权已验证，但还没指向主站")
	require.Equal(t, "shop.example.com", check.Domain)
	require.Empty(t, check.PendingDomain)
	require.Equal(t, "shop.example.com", repo.binding.Domain)

	dns.hosts["shop.example.com"] = []string{"203.0.113.1"}
	check, err = svc.CheckDomain(ctx, 1)
	require.NoError(t, err)
	require.True(t, check.Pointed)
	require.Equal(t, []string{"203.0.113.1"}, check.ResolvedIPs)

	token := repo.binding.Token
	_, err = svc.RequestDomain(ctx, 1, "next.example.com")
	require.NoError(t, err)
	require.Equal(t, token, repo.binding.Token)
	binding, err = svc.RequestDomain(ctx, 1, "")
	require.NoError(t, err)
	require.Empty(t, binding.PendingDomain, "空域名表示放弃")
	require.Equal(t, "shop.example.com", binding.Domain)
}

func TestAgentService_DomainRejections(t *testing.T) {
	ctx := context.Background()
	svc, repo, dns, _ := newAgentDomainServiceForTest(true)
	for _, raw := range []string{"https://shop.example.com", "shop.example.com/path", "shop", "a b.com", "-x.com"} {
		_, err := svc.RequestDomain(ctx, 1, raw)
		require.ErrorIs(t, err, ErrAgentDomainInvalid, raw)
	}
	_, err := svc.RequestDomain(ctx, 1, "shop.example.com:8443")
	require.ErrorIs(t, err, ErrAgentDomainPortUnsupported)
	_, err = svc.RequestDomain(ctx, 1, "taken.example.com")
	require.ErrorIs(t, err, ErrAgentDomainTaken)
	_, err = svc.RequestDomain(ctx, 2, "shop.example.com")
	require.ErrorIs(t, err, ErrAgentRequired)
	_, err = svc.CheckDomain(ctx, 1)
	require.ErrorIs(t, err, ErrAgentDomainInvalid, "还没填域名")

	repo.binding.PendingDomain, repo.binding.Token = "shop.example.com", "t"
	dns.txtErr = &net.DNSError{Err: "timeout", IsTimeout: true}
	_, err = svc.CheckDomain(ctx, 1)
	require.ErrorIs(t, err, ErrAgentDNSUnavailable, "查不到结果不能当成没配好")

	disabled, _, _, _ := newAgentDomainServiceForTest(false)
	_, err = disabled.RequestDomain(ctx, 1, "shop.example.com")
	require.ErrorIs(t, err, ErrAgentDisabled)
	_, err = disabled.CheckDomain(ctx, 1)
	require.ErrorIs(t, err, ErrAgentDisabled)
	_, err = disabled.GetDomainBinding(ctx, 1)
	require.NoError(t, err, "停用后仍可查看")
}

func TestAgentService_IsAgentDomain(t *testing.T) {
	svc, _, _, _ := newAgentDomainServiceForTest(true)
	for domain, want := range map[string]bool{
		"Taken.example.com": true, "other.example.com": false, "": false, "bad domain": false,
	} {
		ok, err := svc.IsAgentDomain(context.Background(), domain)
		require.NoError(t, err)
		require.Equal(t, want, ok, domain)
	}
}

func TestAgentService_DomainTarget(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newAgentDomainServiceForTest(true)
	require.Equal(t, "main.example.com", svc.AdminGetDomainTarget(ctx), "默认用主站前端域名")
	for target, want := range map[string]string{
		" 203.0.113.9 ": "A", "2001:db8::1": "AAAA", "Origin.example.com.": "CNAME",
	} {
		require.NoError(t, svc.AdminSetDomainTarget(ctx, target))
		binding, err := svc.GetDomainBinding(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, want, binding.TargetType, target)
	}
	for _, target := range []string{"https://x.com", "x.com:443", "x", "a b.com"} {
		require.ErrorIs(t, svc.AdminSetDomainTarget(ctx, target), ErrAgentDomainTargetInvalid, target)
	}
	require.NoError(t, svc.AdminSetDomainTarget(ctx, ""))
	require.Equal(t, "main.example.com", svc.AdminGetDomainTarget(ctx))
}

func TestAgentService_SetMarkup(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newAgentDomainServiceForTest(true)
	group, badGroup := int64(3), int64(0)
	val := func(v float64) *float64 { return &v }

	for _, bad := range []float64{0.99, 0, -1, 10.01, math.NaN(), math.Inf(1)} {
		require.ErrorIs(t, svc.SetMarkup(ctx, 1, nil, val(bad)), ErrAgentMarkupInvalid, "%v", bad)
	}
	require.ErrorIs(t, svc.SetMarkup(ctx, 1, nil, nil), ErrAgentMarkupInvalid, "默认倍率不能清空")
	require.ErrorIs(t, svc.SetMarkup(ctx, 1, &badGroup, val(1.2)), ErrAgentGroupInvalid)
	require.ErrorIs(t, svc.SetMarkup(ctx, 2, nil, val(1.2)), ErrAgentRequired)
	require.Empty(t, repo.markups)

	require.NoError(t, svc.SetMarkup(ctx, 1, nil, val(1.23456)))
	require.NoError(t, svc.SetMarkup(ctx, 1, &group, val(1)))
	require.NoError(t, svc.SetMarkup(ctx, 1, &group, val(10)))
	require.NoError(t, svc.SetMarkup(ctx, 1, &group, nil))
	require.Equal(t, []*float64{val(1.2346), val(1), val(10), nil}, repo.markups)

	disabled, _, _, _ := newAgentDomainServiceForTest(false)
	require.ErrorIs(t, disabled.SetMarkup(ctx, 1, nil, val(1.2)), ErrAgentDisabled)
}
