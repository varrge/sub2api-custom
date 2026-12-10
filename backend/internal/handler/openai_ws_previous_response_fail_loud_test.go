package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIResponsesWebSocket_FirstFrameStickyMissFailsLoudlyWithPreviousResponseNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var upstreamHits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()

	groupID := int64(4211)
	accounts := []service.Account{
		{
			ID:          9911,
			Name:        "openai-ws-sticky-miss-acct",
			Platform:    service.PlatformOpenAI,
			Type:        service.AccountTypeAPIKey,
			Status:      service.StatusActive,
			Schedulable: true,
			Concurrency: 2,
			Priority:    1,
			Credentials: map[string]any{
				"api_key":  "sk-first",
				"base_url": upstream.URL,
			},
			Extra: map[string]any{
				"openai_apikey_responses_websockets_v2_enabled": true,
				"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModeCtxPool,
			},
		},
	}

	cfg := &config.Config{}
	cfg.RunMode = config.RunModeSimple
	cfg.Default.RateMultiplier = 1
	cfg.Security.URLAllowlist.Enabled = false
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
	cfg.Gateway.MaxAccountSwitches = 2

	accountRepo := &openAIWSFailoverHandlerAccountRepoStub{accounts: accounts}
	rateLimitSvc := service.NewRateLimitService(accountRepo, nil, cfg, nil, nil)
	billingCacheSvc := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingCacheSvc.Stop)
	gatewaySvc := service.NewOpenAIGatewayService(
		accountRepo,
		nil, nil, nil, nil, nil, nil,
		cfg,
		nil, nil,
		service.NewBillingService(cfg, nil),
		rateLimitSvc,
		billingCacheSvc,
		nil,
		&service.DeferredService{},
		nil, nil, nil, nil, nil, nil, nil,
	)

	cache := &concurrencyCacheMock{
		acquireUserSlotFn: func(ctx context.Context, userID int64, maxConcurrency int, requestID string) (bool, error) {
			return true, nil
		},
		acquireAccountSlotFn: func(ctx context.Context, accountID int64, maxConcurrency int, requestID string) (bool, error) {
			return true, nil
		},
	}
	h := &OpenAIGatewayHandler{
		gatewayService:      gatewaySvc,
		billingCacheService: billingCacheSvc,
		apiKeyService:       &service.APIKeyService{},
		concurrencyHelper:   NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, time.Second),
		maxAccountSwitches:  2,
	}

	apiKey := &service.APIKey{
		ID:      1811,
		GroupID: &groupID,
		User:    &service.User{ID: 1711, Status: service.StatusActive},
		Group:   &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive},
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), apiKey)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: apiKey.User.ID, Concurrency: 1})
		c.Next()
	})
	handlerDone := make(chan struct{})
	router.GET("/openai/v1/responses", func(c *gin.Context) {
		h.ResponsesWebSocket(c)
		close(handlerDone)
	})
	handlerServer := httptest.NewServer(router)
	defer handlerServer.Close()

	dialCtx, cancelDial := context.WithTimeout(context.Background(), 3*time.Second)
	clientConn, _, err := coderws.Dial(
		dialCtx,
		"ws"+strings.TrimPrefix(handlerServer.URL, "http")+"/openai/v1/responses",
		&coderws.DialOptions{CompressionMode: coderws.CompressionContextTakeover},
	)
	cancelDial()
	require.NoError(t, err)
	defer func() { _ = clientConn.CloseNow() }()

	writeCtx, cancelWrite := context.WithTimeout(context.Background(), 3*time.Second)
	err = clientConn.Write(writeCtx, coderws.MessageText, []byte(
		`{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_expired_or_unknown_1","input":[{"type":"message","role":"user","content":"What was the marker?"}]}`,
	))
	cancelWrite()
	require.NoError(t, err)

	readCtx, cancelRead := context.WithTimeout(context.Background(), 3*time.Second)
	msgType, rawEvent, err := clientConn.Read(readCtx)
	cancelRead()
	require.NoError(t, err)
	require.Equal(t, coderws.MessageText, msgType)
	require.Equal(t, "error", gjson.GetBytes(rawEvent, "type").String())
	require.Equal(t, "invalid_request_error", gjson.GetBytes(rawEvent, "error.type").String())
	require.Equal(t, "previous_response_not_found", gjson.GetBytes(rawEvent, "error.code").String())

	readCloseCtx, cancelReadClose := context.WithTimeout(context.Background(), 3*time.Second)
	_, _, closeReadErr := clientConn.Read(readCloseCtx)
	cancelReadClose()
	require.Error(t, closeReadErr)
	var closeErr coderws.CloseError
	require.ErrorAs(t, closeReadErr, &closeErr)
	require.Equal(t, coderws.StatusPolicyViolation, closeErr.Code)
	require.Equal(t, "previous_response_not_found", closeErr.Reason)

	select {
	case <-handlerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not finish after sticky-miss previous_response_not_found")
	}

	require.Equal(t, int32(0), upstreamHits.Load(), "sticky-miss delta must never strip previous_response_id and hit upstream")
}

func TestOpenAIResponsesWebSocket_FirstFrameStickyHitContinuesWithPreviousResponseID(t *testing.T) {
	runImmediateWSContinuation(t, false, "response.completed")
}

func TestOpenAIResponsesWebSocket_ImmediateContinuationDuringFirstTurnBilling(t *testing.T) {
	for _, terminal := range []string{"response.completed", "response.incomplete"} {
		t.Run(terminal, func(t *testing.T) { runImmediateWSContinuation(t, true, terminal) })
	}
}

type wsContinuationBillingBarrier struct {
	service.UsageLogRepository
	started chan struct{}
	release chan struct{}
}

func (b *wsContinuationBillingBarrier) Create(_ context.Context, log *service.UsageLog) (bool, error) {
	if log.RequestID == "resp_ws_sticky_turn_1" {
		close(b.started)
		<-b.release
	}
	return true, nil
}

func runImmediateWSContinuation(t *testing.T, pauseBilling bool, firstTerminal string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	receivedCh := make(chan []byte, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := coderws.Accept(w, r, &coderws.AcceptOptions{CompressionMode: coderws.CompressionContextTakeover})
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()

		for i := 0; i < 2; i++ {
			readCtx, cancelRead := context.WithTimeout(r.Context(), 3*time.Second)
			_, payload, readErr := conn.Read(readCtx)
			cancelRead()
			if readErr != nil {
				return
			}
			receivedCh <- append([]byte(nil), payload...)
			respID := "resp_ws_sticky_turn_1"
			terminal := firstTerminal
			if gjson.GetBytes(payload, "previous_response_id").String() == "resp_ws_sticky_turn_1" {
				respID = "resp_ws_sticky_turn_2"
				terminal = "response.completed"
			}
			writeCtx, cancelWrite := context.WithTimeout(r.Context(), 3*time.Second)
			_ = conn.Write(writeCtx, coderws.MessageText, []byte(`{"type":"`+terminal+`","response":{"id":"`+respID+`","model":"gpt-5.1","usage":{"input_tokens":5,"output_tokens":2}}}`))
			cancelWrite()
		}
	}))
	defer upstream.Close()

	groupID := int64(4212)
	accounts := []service.Account{
		{
			ID:          9912,
			Name:        "openai-ws-sticky-hit-acct",
			Platform:    service.PlatformOpenAI,
			Type:        service.AccountTypeAPIKey,
			Status:      service.StatusActive,
			Schedulable: true,
			Concurrency: 2,
			Priority:    1,
			Credentials: map[string]any{
				"api_key":  "sk-first",
				"base_url": upstream.URL,
			},
			Extra: map[string]any{
				"openai_apikey_responses_websockets_v2_enabled": true,
				"openai_apikey_responses_websockets_v2_mode":    service.OpenAIWSIngressModeCtxPool,
			},
		},
	}

	cfg := &config.Config{}
	cfg.RunMode = config.RunModeSimple
	cfg.Default.RateMultiplier = 1
	cfg.Security.URLAllowlist.Enabled = false
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
	cfg.Gateway.MaxAccountSwitches = 2

	var usageRepo service.UsageLogRepository
	barrier := &wsContinuationBillingBarrier{started: make(chan struct{}), release: make(chan struct{})}
	if pauseBilling {
		usageRepo = barrier
	}
	accountRepo := &openAIWSFailoverHandlerAccountRepoStub{accounts: accounts}
	rateLimitSvc := service.NewRateLimitService(accountRepo, nil, cfg, nil, nil)
	billingCacheSvc := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingCacheSvc.Stop)
	gatewaySvc := service.NewOpenAIGatewayService(
		accountRepo,
		usageRepo, nil, nil, nil, nil, nil,
		cfg,
		nil, nil,
		service.NewBillingService(cfg, nil),
		rateLimitSvc,
		billingCacheSvc,
		nil,
		&service.DeferredService{},
		nil, nil, nil, nil, nil, nil, nil,
	)

	cache := &concurrencyCacheMock{
		acquireUserSlotFn: func(ctx context.Context, userID int64, maxConcurrency int, requestID string) (bool, error) {
			return true, nil
		},
		acquireAccountSlotFn: func(ctx context.Context, accountID int64, maxConcurrency int, requestID string) (bool, error) {
			return true, nil
		},
	}
	h := &OpenAIGatewayHandler{
		gatewayService:      gatewaySvc,
		billingCacheService: billingCacheSvc,
		apiKeyService:       &service.APIKeyService{},
		concurrencyHelper:   NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, time.Second),
		maxAccountSwitches:  2,
	}

	apiKey := &service.APIKey{
		ID:      1812,
		GroupID: &groupID,
		User:    &service.User{ID: 1712, Status: service.StatusActive},
		Group:   &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive},
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), apiKey)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: apiKey.User.ID, Concurrency: 1})
		c.Next()
	})
	router.GET("/openai/v1/responses", h.ResponsesWebSocket)
	handlerServer := httptest.NewServer(router)
	defer handlerServer.Close()
	defer close(barrier.release)

	dial := func() *coderws.Conn {
		dialCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		conn, _, err := coderws.Dial(
			dialCtx,
			"ws"+strings.TrimPrefix(handlerServer.URL, "http")+"/openai/v1/responses",
			&coderws.DialOptions{CompressionMode: coderws.CompressionContextTakeover},
		)
		require.NoError(t, err)
		return conn
	}

	// Socket A: seed turn 1 so sticky response -> account + conn is bound.
	connA := dial()
	writeCtx, cancelWrite := context.WithTimeout(context.Background(), 3*time.Second)
	require.NoError(t, connA.Write(writeCtx, coderws.MessageText, []byte(
		`{"type":"response.create","model":"gpt-5.1","store":false,"input":[{"type":"message","role":"user","content":"Remember PLUM"}]}`,
	)))
	cancelWrite()
	readCtx, cancelRead := context.WithTimeout(context.Background(), 3*time.Second)
	_, msgA, err := connA.Read(readCtx)
	cancelRead()
	require.NoError(t, err)
	require.Equal(t, firstTerminal, gjson.GetBytes(msgA, "type").String())
	require.Equal(t, "resp_ws_sticky_turn_1", gjson.GetBytes(msgA, "response.id").String())
	if pauseBilling {
		defer func() { _ = connA.CloseNow() }()
		select {
		case <-barrier.started:
		case <-time.After(3 * time.Second):
			t.Fatal("first turn did not reach usage recording")
		}
	} else {
		require.NoError(t, connA.Close(coderws.StatusNormalClosure, "done"))
	}

	// Socket B: reconnect with valid bound previous_response_id.
	connB := dial()
	defer func() { _ = connB.CloseNow() }()
	writeCtx2, cancelWrite2 := context.WithTimeout(context.Background(), 3*time.Second)
	secondFrame := []byte(
		`{"type":"response.create","model":"gpt-5.1","store":false,"previous_response_id":"resp_ws_sticky_turn_1","input":[{"type":"message","role":"user","content":"Which word?"}]}`,
	)
	if pauseBilling {
		// This API-key response can be continued over a second upstream socket.
		secondFrame = []byte(`{"type":"response.create","model":"gpt-5.1","store":true,"previous_response_id":"resp_ws_sticky_turn_1","input":"Which word?"}`)
	}
	require.NoError(t, connB.Write(writeCtx2, coderws.MessageText, secondFrame))
	cancelWrite2()
	if pauseBilling {
		owned, err := gatewaySvc.ValidateOpenAIWSTurnParent(context.Background(), groupID, "resp_ws_sticky_turn_1", apiKey.User.ID, apiKey.ID, accounts[0].ID)
		require.NoError(t, err)
		require.True(t, owned, "both bindings must be available while the earlier turn is still billing")
	}
	readCtx2, cancelRead2 := context.WithTimeout(context.Background(), 3*time.Second)
	_, msgB, err := connB.Read(readCtx2)
	cancelRead2()
	require.NoError(t, err)
	require.Equal(t, "response.completed", gjson.GetBytes(msgB, "type").String())
	require.Equal(t, "resp_ws_sticky_turn_2", gjson.GetBytes(msgB, "response.id").String())

	<-receivedCh
	secondUpstreamPayload := <-receivedCh
	require.Equal(t, "resp_ws_sticky_turn_1", gjson.GetBytes(secondUpstreamPayload, "previous_response_id").String())
}

func TestOpenAIResponsesWebSocket_GrokStoredParentUsesOriginalAccount(t *testing.T) {
	got := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
		seedPayload:       `{"type":"response.create","model":"public-alias","input":"first turn"}`,
		firstPayload:      `{"type":"response.create","model":"public-alias","previous_response_id":"resp_grok_test","input":[{"type":"message","role":"user","content":"full history"}]}`,
		group:             compositeWSGroup("public-alias"),
		accountPlatform:   service.PlatformGrok,
		ingressMode:       service.OpenAIWSIngressModeCtxPool,
		compositeResolver: compositeWSResolver(service.PlatformGrok, service.CompositeRouteEndpointResponses, "grok-4.3"),
	})
	require.Len(t, got.upstreamPayloads, 1)
	require.Equal(t, int64(9901), got.log.AccountID, "the parent belongs to the lower-priority account")
	require.Equal(t, "resp_grok_test", gjson.GetBytes(got.upstreamPayloads[0], "previous_response_id").String())
	require.Equal(t, "grok-4.3", gjson.GetBytes(got.upstreamPayloads[0], "model").String())
	require.Equal(t, "response.completed", gjson.GetBytes(got.clientEvents[0], "type").String())
}
