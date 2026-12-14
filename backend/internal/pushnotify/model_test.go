package pushnotify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testChannel() Channel {
	return Channel{ID: "ops-1", Name: "运营通知", Enabled: true, Type: "webhook", Credential: "https://example.com/push?key=secret", Events: append([]string{}, Events...), TitleTemplate: "{{event_name}} · {{site_name}}", BodyTemplate: "## {{event_name}}\n\n{{summary}}\n\n{{details}}", TagsTemplate: "运营|{{event_name}}", WebhookFormat: "json", QuotaThreshold: 20}
}

func TestValidationRenderingAndMasking(t *testing.T) {
	c := testChannel()
	require.NoError(t, validateChannel(c))
	e := Sample("monthcard.purchased")
	e.Values["summary"] = "<img src=x> [link](secret) **name**"
	m, err := Render(c, e, "测试站点")
	require.NoError(t, err)
	require.Contains(t, m.Title, "月卡购买成功")
	require.Contains(t, m.Body, "&lt;img src=x&gt; \\[link\\](secret) \\*\\*name\\*\\*")
	require.Contains(t, m.Body, "**用户 ID**")
	c.EventSince = map[string]time.Time{"payment.recharged": time.Now()}
	raw, err := json.Marshal(publicConfig(Config{Channels: []Channel{c}}))
	require.NoError(t, err)
	require.NotContains(t, string(raw), "secret")
	require.NotContains(t, string(raw), "event_since")
	require.Contains(t, string(raw), `"configured":true`)
	require.Equal(t, "https://example.com/push?key=secret", c.Credential)

	for _, mutate := range []func(*Channel){
		func(c *Channel) { c.ID = "id\r\ninjected" },
		func(c *Channel) { c.Events = []string{"bad"} },
		func(c *Channel) { c.Events = []string{Events[0], Events[0]} },
		func(c *Channel) { c.TitleTemplate = "{{missing}}" },
		func(c *Channel) { c.BodyTemplate = "{{ broken }" },
		func(c *Channel) { c.QuotaThreshold = -1 },
	} {
		bad := testChannel()
		mutate(&bad)
		require.ErrorIs(t, validateChannel(bad), ErrInvalid)
	}
	for _, endpoint := range []string{"http://localhost/a", "http://127.0.0.1/a", "https://[::1]/", "http://10.0.0.1/", "https://user:secret@example.com/", "file:///etc/passwd", "https://example.com/#secret"} {
		bad := testChannel()
		bad.Credential = endpoint
		require.ErrorIs(t, validateChannel(bad), ErrInvalid, endpoint)
	}
	c.Type, c.Credential = "serverchan", "SCT123secret"
	endpoint, err := destination(c)
	require.NoError(t, err)
	require.Equal(t, "https://sctapi.ftqq.com/SCT123secret.send", endpoint)
	c.Credential = "sctp123tsecret"
	endpoint, err = destination(c)
	require.NoError(t, err)
	require.Equal(t, "https://123.push.ft07.com/send/sctp123tsecret.send", endpoint)
	c.TitleTemplate = strings.Repeat("卡", 40)
	m, err = Render(c, e, "站点")
	require.NoError(t, err)
	require.Len(t, []rune(m.Title), 32)
}

func TestServerchanSendKeyOpaqueToken(t *testing.T) {
	for _, tc := range []struct{ name, token string }{
		{"hyphen", "demo-token"},
		{"underscore", "demo_token"},
		{"dots", "demo.payload.signature"},
		{"tilde", "demo~token"},
		{"long-token", strings.Repeat("a", 320)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testChannel()
			c.Type, c.Credential = "serverchan", "sctp123t"+tc.token
			require.NoError(t, validateChannel(c))
			endpoint, err := destination(c)
			require.NoError(t, err)
			require.Equal(t, "https://123.push.ft07.com/send/"+c.Credential+".send", endpoint)
		})
	}
}

func TestServerchanSendKeyValidationErrors(t *testing.T) {
	for _, tc := range []struct{ name, key, message string }{
		{"empty", " \n\t", "请填写 Server 酱 SendKey"},
		{"prefix", "wrong-secret", "SCT 或 sctp 开头"},
		{"max-case", "SCX-123-ABCDEFGHIJKLMNOPQRSTUVWX", "scx-"},
		{"max-uid", "scx-abc-ABCDEFGHIJKLMNOPQRSTUVWX", "数字 UID"},
		{"max-short", "scx-123-secret", "24 位"},
		{"max-long", "scx-123-ABCDEFGHIJKLMNOPQRSTUVWXY", "24 位"},
		{"max-invalid-character", "scx-123-ABCDEFGHIJKLMNOPQRSTUVW_", "24 位"},
		{"missing-uid", "sctptsecret", "sctp<数字 UID>t<密钥>"},
		{"missing-separator", "sctp123secret", "sctp<数字 UID>t<密钥>"},
		{"empty-sc3-token", "sctp123t", "sctp<数字 UID>t<密钥>"},
		{"empty-turbo-token", "SCT", "SCT 后缺少密钥内容"},
		{"url", "https://123.push.ft07.com/send/sctp123tsecret.send", "完整 SendKey"},
		{"whitespace", "sctp123tsecret token", "空白或不支持的字符"},
		{"invisible-space", "sctp123tsecret\u200b", "空白或不支持的字符"},
		{"control", "sctp123tsecret\x00", "空白或不支持的字符"},
		{"path", "sctp123tsecret/other", "空白或不支持的字符"},
		{"query", "sctp123tsecret?other", "空白或不支持的字符"},
		{"fragment", "sctp123tsecret#other", "空白或不支持的字符"},
		{"escape", "sctp123tsecret%2fother", "空白或不支持的字符"},
		{"too-long", "sctp123t" + strings.Repeat("a", 4096), "超过 4096 个字符"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint, err := destination(Channel{Type: "serverchan", Credential: tc.key})
			require.ErrorIs(t, err, ErrInvalid)
			require.ErrorContains(t, err, tc.message)
			require.NotContains(t, err.Error(), "secret")
			require.Empty(t, endpoint)
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const testMaxKey = "scx-123-aB1234567890cD1234567890"

func TestServerchanMaxRenderingAndMasking(t *testing.T) {
	channel := testChannel()
	channel.Type, channel.Credential = "serverchan", testMaxKey
	channel.TitleTemplate = strings.Repeat("测", 105)
	channel.BodyTemplate = strings.Repeat("文", 10922) + "ab"
	require.NoError(t, validateChannel(channel))
	masked := publicConfig(Config{Channels: []Channel{channel}}).Channels[0]
	require.Empty(t, masked.Credential)
	require.Equal(t, "123.max.ft07.com", masked.EndpointHint)
	for _, input := range []Channel{channel, masked, {Type: "serverchan", EndpointHint: "max.ft07.com", TitleTemplate: channel.TitleTemplate, BodyTemplate: channel.BodyTemplate}} {
		message, err := Render(input, Sample("team.full"), "站点")
		require.NoError(t, err)
		require.Equal(t, strings.Repeat("测", 100), message.Title)
		require.Len(t, message.Body, 32*1024)
	}
	channel.BodyTemplate = "{{summary}}"
	_, err := Render(channel, Event{Values: map[string]string{"summary": strings.Repeat("文", 10923)}}, "站点")
	require.ErrorIs(t, err, ErrInvalid)
}

func TestServerchanMaxDelivery(t *testing.T) {
	channel := testChannel()
	channel.Type, channel.Credential, channel.ServerchanChannel = "serverchan", " "+testMaxKey+" ", "9|18"
	delivery := Delivery{Event: "team.full", EventKey: "42", Title: "已满团", Body: "## 详情", Tags: "月卡|运营"}
	for _, test := range []struct {
		name, response string
		status         int
		success        bool
	}{
		{"accepted", `{"pushid":"401","message_id":"401"}`, 200, true},
		{"old response", `{"code":0}`, 200, false},
		{"missing id", `{"pushid":"401"}`, 200, false},
		{"mismatched ids", `{"pushid":"401","message_id":"402"}`, 200, false},
		{"invalid ids", `{"pushid":"error","message_id":"error"}`, 200, false},
		{"invalid response", `INVALID`, 200, false},
		{"wrong status", `{"pushid":"401","message_id":"401"}`, 201, false},
		{"unauthorized", testMaxKey, 401, false},
		{"forbidden", testMaxKey, 403, false},
		{"limited", "", 429, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			sender := &Sender{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodPost, request.Method)
				require.Equal(t, "https://123.max.ft07.com/v1/send", request.URL.String())
				require.Equal(t, "Bearer "+testMaxKey, request.Header.Get("Authorization"))
				require.Equal(t, "application/json", request.Header.Get("Content-Type"))
				require.Equal(t, "ops-1:team.full:42", request.Header.Get("X-Notification-ID"))
				body, err := io.ReadAll(request.Body)
				require.NoError(t, err)
				require.JSONEq(t, `{"title":"已满团","desp":"## 详情","tags":["月卡","运营"]}`, string(body))
				return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.response))}, nil
			})}}
			err := sender.Send(context.Background(), channel, delivery)
			if test.success {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.NotContains(t, err.Error(), testMaxKey)
			}
		})
	}
}

func TestSenderPayloadAndProviderAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		name, kind, key, format, response string
		status                            int
		wantError                         bool
	}{
		{"json", "webhook", "https://example.com/hook", "json", "", 204, false},
		{"form", "webhook", "https://example.com/hook", "form", "ok", 200, false},
		{"turbo", "serverchan", "SCT123secret", "", `{"code":0}`, 200, false},
		{"sc3", "serverchan", "sctp123tsecret", "", `{"code":0}`, 200, false},
		{"sc3-app-key", "serverchan", "sctp123tsecret_token-1.payload~signature", "", `{"code":0}`, 200, false},
		{"provider-error", "serverchan", "SCT123secret", "", `{"code":40001,"message":"SCT123secret"}`, 200, true},
		{"bad-json", "serverchan", "SCT123secret", "", "ok", 200, true},
		{"redirect", "webhook", "https://example.com/hook", "json", "", 302, true},
		{"rate-limit", "webhook", "https://example.com/hook", "json", "secret", 429, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testChannel()
			c.Type, c.Credential, c.WebhookFormat = tc.kind, tc.key, tc.format
			d := Delivery{Event: "team.full", EventKey: "42", Title: "已满团", Body: "## 详情", Tags: "月卡|运营", OccurredAt: time.Now()}
			s := &Sender{client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "POST", r.Method)
				require.Empty(t, r.Header.Get("Authorization"))
				if strings.HasPrefix(tc.key, "sctp") {
					require.Equal(t, "123.push.ft07.com", r.URL.Host)
					require.Equal(t, "/send/"+tc.key+".send", r.URL.Path)
					require.Empty(t, r.URL.RawQuery)
				}
				require.Equal(t, "ops-1:team.full:42", r.Header.Get("X-Notification-ID"))
				b, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				fields := map[string]string{}
				if tc.format == "json" {
					require.Equal(t, "application/json", r.Header.Get("Content-Type"))
					require.NoError(t, json.Unmarshal(b, &fields))
				} else {
					v, err := url.ParseQuery(string(b))
					require.NoError(t, err)
					for k := range v {
						fields[k] = v.Get(k)
					}
				}
				require.Equal(t, d.Title, fields["title"])
				require.Contains(t, fields["desp"], d.Body)
				require.Equal(t, d.Tags, fields["tags"])
				if tc.kind == "webhook" {
					require.Equal(t, d.Event, fields["event"])
					require.Equal(t, "42", fields["event_id"])
				}
				if tc.name == "turbo" {
					require.Contains(t, fields["desp"], "**标签**")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.response)), Header: http.Header{}}, nil
			})}}
			err := s.Send(context.Background(), c, d)
			if tc.wantError {
				require.Error(t, err)
				require.NotContains(t, err.Error(), "secret")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestSenderRejectsPrivateResolvedAddresses(t *testing.T) {
	s := NewSender()
	transport, ok := s.client.Transport.(*http.Transport)
	require.True(t, ok)
	for _, host := range []string{"127.0.0.1:443", "[::1]:443", "100.64.0.1:443", "192.168.1.1:80"} {
		_, err := transport.DialContext(context.Background(), "tcp", host)
		require.ErrorContains(t, err, "private push host rejected")
	}
	require.Nil(t, transport.Proxy)
	require.Equal(t, http.ErrUseLastResponse, s.client.CheckRedirect(nil, nil))
}

func TestAdminActivitySampleExposesAttributionFields(t *testing.T) {
	e := Sample("admin.activity")
	if e.Kind != "admin.activity" {
		t.Fatalf("kind = %q", e.Kind)
	}
	for _, key := range []string{"action", "method", "path", "client_ip", "auth_method", "status_code", "request_id"} {
		if e.Values[key] == "" {
			t.Fatalf("missing sample field %q", key)
		}
	}
}
