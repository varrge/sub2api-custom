package securityaudit

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

var interactionAuditInputs = []struct {
	name, body, latest string
}{
	{"string", `{"input":"audit sentinel"}`, "audit sentinel"},
	{"text blocks", `{"input":[{"type":"text","text":"audit sentinel"},{"type":"image","data":"ignored-media","text":"ignored-image-text"},{"type":"function_result","result":"ignored-tool","text":"ignored-tool-text"}]}`, "audit sentinel"},
	{"conversation", `{"input":[{"role":"user","content":"earlier sentinel"},{"role":"model","content":[{"type":"text","text":"previous sentinel"}]},{"role":"user","content":[{"type":"text","text":"audit sentinel"}]}]}`, "audit sentinel"},
	{"parts conversation", `{"input":[{"role":"user","parts":[{"text":"earlier sentinel"}]},{"role":"model","parts":[{"text":"previous sentinel"}]},{"role":"user","parts":[{"text":"audit sentinel"},{"functionResponse":{"response":{"text":"ignored-tool"}}}]}]}`, "audit sentinel"},
	{"single turn", `{"input":{"role":"user","content":[{"type":"text","text":"audit sentinel"}]}}`, "audit sentinel"},
	{"single text", `{"input":{"type":"text","text":"audit sentinel"}}`, "audit sentinel"},
}

func TestGeminiInteractionsBlockingAuditInvokesEvaluator(t *testing.T) {
	for _, tc := range interactionAuditInputs {
		t.Run(tc.name, func(t *testing.T) {
			seen := []string{}
			repo := &fakeJobRepository{}
			evaluator := NewGuardEvaluator(PromptScannerFunc(func(_ context.Context, _ ActiveEndpoint, text string, _ []string) (*NormalizedResult, error) {
				seen = append(seen, text)
				return &NormalizedResult{Decision: EventCritical, RiskLevel: RiskCritical, Action: ActionBlock,
					ScannerScores: map[string]float64{}, ScannerEvidence: map[string]string{}}, nil
			}), repo, NewAtomicMetrics())
			cfg := guardConfig(ActiveEndpoint{ID: "fixture", Enabled: true, TimeoutMS: 1000, InputLimit: 4096})
			cfg.AllGroups, cfg.BlockingLatestTurnOnly = true, true
			engine := &PromptService{config: &fakeConfigStore{active: true, cfg: cfg}, evaluator: evaluator}
			decision := NewCoordinator(nil, engine).Check(context.Background(), Request{Protocol: "gemini", Endpoint: "/v1beta/interactions", Body: []byte(tc.body)})
			require.Equal(t, []string{tc.latest}, seen, "the harmless fixture scanner blocks the latest text")
			require.Equal(t, DecisionBlock, decision.Kind)
			require.False(t, decision.AllowNextStage)
			require.Equal(t, http.StatusForbidden, decision.HTTPStatus)
			require.Equal(t, 1, repo.recordBlockingCalls)
		})
	}
}

func TestGeminiInteractionsAsyncAuditEnqueuesSnapshot(t *testing.T) {
	for _, tc := range interactionAuditInputs {
		t.Run(tc.name, func(t *testing.T) {
			trace := []string{}
			repo := &fakeJobRepository{trace: &trace}
			payload := &fakePayloadStore{trace: &trace}
			store := &fakeConfigStore{active: true, cfg: asyncConfig()}
			engine := &PromptService{config: store, enqueuer: NewEnqueuer(store, repo, payload),
				background: context.Background(), enqueueSlots: make(chan struct{}, 1)}
			decision := NewCoordinator(nil, engine).Check(context.Background(), Request{Protocol: "gemini", Endpoint: "/v1beta/interactions", Body: []byte(tc.body)})
			require.True(t, decision.AllowNextStage)
			require.NoError(t, engine.Shutdown(context.Background()))
			require.Equal(t, []string{"create_staging", "payload_set", "publish_queued"}, trace)
			require.Contains(t, payload.values[1], tc.latest)
			require.Contains(t, repo.createdSnapshot.FullPrompt, tc.latest)
			require.NotContains(t, payload.values[1], "ignored-")
			require.Empty(t, repo.createdSnapshot.ScanText, "raw scan input stays in the expiring payload store")
			require.NotContains(t, repo.createdSnapshot.RedactedPreview, tc.latest)
			if strings.Contains(tc.name, "conversation") {
				require.Contains(t, repo.createdSnapshot.FullPrompt, "earlier sentinel")
				require.Contains(t, repo.createdSnapshot.FullPrompt, "previous sentinel")
			}
		})
	}
}

func TestGeminiInteractionsSnapshotPreservesRolesAndFiltersNonText(t *testing.T) {
	req := Request{Protocol: "gemini", Body: []byte(`{"system_instruction":"system sentinel","input":[
		{"role":"user","content":"earlier sentinel"},
		{"role":"model","content":[{"type":"text","text":"previous sentinel"}]},
		{"type":"function_result","result":"ignored-tool","text":"ignored-tool-text"},
		{"role":"user","content":[{"type":"text","text":"latest first"},{"type":"text","text":"latest second"},{"type":"audio","text":"ignored-audio"}]},
		{"role":"unknown","content":"ignored-role"}
	]}`)}
	full, err := ExtractPromptSnapshot(req)
	require.NoError(t, err)
	require.Equal(t, 5, full.MessageCount)
	require.Contains(t, full.FullPrompt, "system sentinel")
	require.Contains(t, full.FullPrompt, "earlier sentinel")
	require.NotContains(t, full.FullPrompt, "ignored-")
	latest, err := ExtractBlockingPromptSnapshot(req, true)
	require.NoError(t, err)
	require.Equal(t, "latest first\n\nlatest second"+promptAuditPrioritySeparator+"previous sentinel", latest.ScanText)
	for _, body := range []string{
		`{"input":[{"type":"function_result","result":"ignored","text":"ignored"}]}`,
		`{"input":{"type":"image","text":"ignored"}}`,
		`{"input":[{"role":"user","content":[{"type":"function_result","text":"ignored"}]}]}`,
		`{"input":{"metadata":{"text":"ignored"}}}`,
	} {
		_, err := ExtractPromptSnapshot(Request{Protocol: "gemini", Body: []byte(body)})
		require.ErrorIs(t, err, ErrNoPromptText, body)
	}
}

func TestGeminiInteractionsSnapshotKeepsExistingPrivacyAndLimits(t *testing.T) {
	text := "audit sentinel email@example.com " + strings.Repeat("long prompt ", 7000) + "end"
	body, err := json.Marshal(map[string]any{"input": text})
	require.NoError(t, err)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "gemini", Body: body})
	require.NoError(t, err)
	require.Equal(t, text, snapshot.ScanText, "scan input must not be truncated")
	require.Equal(t, utf8.RuneCountInString(text), snapshot.PromptLength)
	require.Equal(t, DefaultFullPromptMaxRunes+1, utf8.RuneCountInString(snapshot.FullPrompt))
	require.LessOrEqual(t, utf8.RuneCountInString(snapshot.RedactedPreview), 28)
	require.NotContains(t, snapshot.RedactedPreview, "email@example.com")
}
