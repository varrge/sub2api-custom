package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
)

type geminiOpenAIProtocol int

const (
	geminiOpenAIProtocolChatCompletions geminiOpenAIProtocol = iota
	geminiOpenAIProtocolResponses
)

type geminiOpenAIForwardOptions struct {
	openAIControls     map[string]json.RawMessage
	protocol           geminiOpenAIProtocol
	responseFormat     json.RawMessage
	includeUsage       bool
	clientToolMapping  apicompat.ResponsesClientToolMapping
	storeResponseState bool
	resolvedInputItems []json.RawMessage
}

// ForwardAsResponses serves Responses clients through a Gemini account's selected
// upstream protocol. With store enabled (the default), subsequent requests can
// replay the conversation by response ID even when the upstream is stateless.
func (s *GeminiMessagesCompatService) ForwardAsResponses(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*ForwardResult, error) {
	startTime := time.Now()
	if !json.Valid(body) {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", "Failed to parse request body")
	}

	normalizedBody, normalized, err := normalizeOpenAIResponsesLegacyIngressWithConfig(s.cfg, body)
	if err != nil {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", err.Error())
	}
	if normalized {
		body = normalizedBody
	}

	resolvedBody, resolvedInputItems, shouldStore, prevID, err := s.resolveGeminiResponsesPreviousHistory(ctx, c, body)
	if err != nil {
		if errors.Is(err, ErrGeminiResponsesStateNotFound) {
			return nil, s.writeGeminiResponsesError(
				c,
				http.StatusBadRequest,
				"invalid_request_error",
				"previous_response_not_found",
				"previous_response_id",
				fmt.Sprintf("Previous response with id %q not found.", prevID),
			)
		}
		if prevID != "" {
			return nil, s.writeGeminiResponsesError(c, http.StatusServiceUnavailable, "api_error", "server_error", "", "Failed to load previous response state")
		}
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", err.Error())
	}

	adaptedBody, clientToolMapping, err := adaptResponsesClientToolsForAnthropic(resolvedBody)
	if err != nil {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", err.Error())
	}

	var responsesReq apicompat.ResponsesRequest
	if err := json.Unmarshal(adaptedBody, &responsesReq); err != nil {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", "Failed to parse request body")
	}
	if strings.TrimSpace(responsesReq.Model) == "" {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "model", "model is required")
	}

	originalModel := responsesReq.Model
	clientStream := responsesReq.Stream
	var controls map[string]json.RawMessage
	requestedReasoning := responsesReq.Reasoning
	if account.IsGeminiOpenAIUpstream() {
		responsesReq.Model = account.GetMappedModel(originalModel)
		controls, err = geminiResponsesOpenAIControls(adaptedBody, &responsesReq, account.GetGeminiUpstreamProtocol())
		if err != nil {
			return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", err.Error())
		}
		// Keep OpenAI effort on the outgoing request without generating a Gemini thinking budget.
		responsesReq.Reasoning = nil
	}

	anthropicReq, err := apicompat.ResponsesToAnthropicRequest(&responsesReq)
	if err != nil {
		return nil, s.writeGeminiResponsesError(c, http.StatusBadRequest, "invalid_request_error", "", "", err.Error())
	}
	anthropicReq.Model = originalModel
	anthropicReq.Stream = clientStream

	claudeBody, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("marshal responses compat request: %w", err)
	}

	var responseFormat json.RawMessage
	if !account.IsGeminiOpenAIUpstream() && responsesReq.Text != nil && len(responsesReq.Text.Format) > 0 {
		responseFormat = responsesReq.Text.Format
	}

	result, err := s.forwardClaudeBodyAsOpenAI(ctx, c, account, claudeBody, originalModel, clientStream, startTime, geminiOpenAIForwardOptions{
		protocol:           geminiOpenAIProtocolResponses,
		openAIControls:     controls,
		responseFormat:     responseFormat,
		clientToolMapping:  clientToolMapping,
		storeResponseState: shouldStore,
		resolvedInputItems: resolvedInputItems,
	})
	if result != nil && account.IsGeminiOpenAIUpstream() && requestedReasoning != nil && requestedReasoning.Effort != "" {
		result.ReasoningEffort = &requestedReasoning.Effort
	}
	return result, err
}

func geminiResponseToResponses(
	geminiResp map[string]any,
	originalModel string,
	rawData []byte,
	usageOverride *ClaudeUsage,
) (*apicompat.ResponsesResponse, *ClaudeUsage, error) {
	claudeRespMap, usage := convertGeminiToClaudeMessage(geminiResp, originalModel, rawData, true)
	if usageOverride != nil && (usageOverride.InputTokens > 0 || usageOverride.OutputTokens > 0 || usageOverride.CacheReadInputTokens > 0) {
		usage = usageOverride
		if usageMap, ok := claudeRespMap["usage"].(map[string]any); ok {
			usageMap["input_tokens"] = usage.InputTokens
			usageMap["output_tokens"] = usage.OutputTokens
			if usage.CacheReadInputTokens > 0 {
				usageMap["cache_read_input_tokens"] = usage.CacheReadInputTokens
			}
		}
	}

	claudeBytes, err := json.Marshal(claudeRespMap)
	if err != nil {
		return nil, nil, err
	}
	var anthropicResp apicompat.AnthropicResponse
	if err := json.Unmarshal(claudeBytes, &anthropicResp); err != nil {
		return nil, nil, err
	}
	responsesResp := apicompat.AnthropicToResponsesResponse(&anthropicResp)

	if groundingInfo := extractGeminiGroundingMetadata(geminiResp); groundingInfo != nil {
		var fullText strings.Builder
		for _, item := range responsesResp.Output {
			if item.Type != "message" {
				continue
			}
			for _, part := range item.Content {
				if part.Type == "output_text" && !strings.HasPrefix(part.Text, "![image](data:") {
					_, _ = fullText.WriteString(part.Text)
				}
			}
		}
		if annotations := geminiGroundingToResponsesAnnotations(groundingInfo, fullText.String()); len(annotations) > 0 {
			attached := false
			for i := range responsesResp.Output {
				if responsesResp.Output[i].Type != "message" {
					continue
				}
				for j := range responsesResp.Output[i].Content {
					part := &responsesResp.Output[i].Content[j]
					if part.Type == "output_text" && !strings.HasPrefix(part.Text, "![image](data:") {
						part.Annotations = annotations
						attached = true
						break
					}
				}
				if attached {
					break
				}
			}
		}
		if wsItems := geminiGroundingToResponsesWebSearchItems(groundingInfo); len(wsItems) > 0 {
			responsesResp.Output = append(wsItems, responsesResp.Output...)
		}
	}

	return responsesResp, usage, nil
}

func (s *GeminiMessagesCompatService) writeGeminiResponsesJSON(
	ctx context.Context,
	c *gin.Context,
	responsesResp *apicompat.ResponsesResponse,
	opts geminiOpenAIForwardOptions,
) error {
	responsesResp.ID = geminiResponsesIDPrefix + strings.TrimPrefix(responsesResp.ID, "msg_")
	respBytes, err := json.Marshal(responsesResp)
	if err != nil {
		return s.writeGeminiResponsesError(c, http.StatusBadGateway, "upstream_error", "upstream_error", "", "Failed to marshal response")
	}
	if restored, changed, restoreErr := apicompat.RestoreResponsesClientToolPayload(respBytes, opts.clientToolMapping); restoreErr == nil && changed {
		respBytes = restored
		if opts.storeResponseState {
			var restoredResp apicompat.ResponsesResponse
			if json.Unmarshal(respBytes, &restoredResp) == nil {
				responsesResp = &restoredResp
			}
		}
	}
	if opts.storeResponseState && responsesResp != nil {
		s.saveGeminiResponsesState(ctx, c, responsesResp.ID, opts.resolvedInputItems, responsesResp.Output)
	}
	c.Data(http.StatusOK, "application/json", respBytes)
	return nil
}

func (s *GeminiMessagesCompatService) writeGeminiResponsesError(c *gin.Context, status int, errType, code, param, message string) error {
	MarkResponseCommitted(c)
	errBody := gin.H{
		"type":    errType,
		"message": message,
	}
	if code != "" {
		errBody["code"] = code
	} else if errType != "" {
		errBody["code"] = errType
	}
	if param != "" {
		errBody["param"] = param
	}
	c.JSON(status, gin.H{
		"error": errBody,
	})
	return fmt.Errorf("%s", message)
}

// Retain only generation controls with a defined representation in the chosen
// protocol. The normal Gemini path still validates and converts content.
func geminiResponsesOpenAIControls(body []byte, request *apicompat.ResponsesRequest, protocol string) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	decode := func(field string, target any) error {
		if len(raw[field]) == 0 {
			return nil
		}
		decoder := json.NewDecoder(bytes.NewReader(raw[field]))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(target); err != nil {
			return fmt.Errorf("unsupported %s: %w", field, err)
		}
		return nil
	}
	if err := decode("reasoning", &request.Reasoning); err != nil {
		return nil, err
	}
	if request.Reasoning != nil {
		switch request.Reasoning.Effort {
		case "", "none", "minimal", "low", "medium", "high", "xhigh":
		default:
			return nil, fmt.Errorf("unsupported reasoning.effort %q", request.Reasoning.Effort)
		}
		switch request.Reasoning.Summary {
		case "", "auto", "concise", "detailed":
		default:
			return nil, fmt.Errorf("unsupported reasoning.summary %q", request.Reasoning.Summary)
		}
		if protocol == GeminiUpstreamChatCompletions && request.Reasoning.Summary != "" {
			return nil, errors.New("reasoning.summary cannot be represented by Chat Completions")
		}
	}
	if err := decode("text", &request.Text); err != nil {
		return nil, err
	}
	if request.Text != nil {
		switch request.Text.Verbosity {
		case "", "low", "medium", "high":
		default:
			return nil, fmt.Errorf("unsupported text.verbosity %q", request.Text.Verbosity)
		}
		if protocol == GeminiUpstreamChatCompletions && request.Text.Verbosity != "" {
			return nil, errors.New("text.verbosity is unsupported by the Chat Completions bridge")
		}
		if len(request.Text.Format) > 0 {
			var format struct {
				Type        string          `json:"type"`
				Name        string          `json:"name,omitempty"`
				Description string          `json:"description,omitempty"`
				Schema      json.RawMessage `json:"schema,omitempty"`
				Strict      *bool           `json:"strict,omitempty"`
			}
			raw["text.format"] = request.Text.Format
			if err := decode("text.format", &format); err != nil {
				return nil, err
			}
			switch format.Type {
			case "text", "json_object":
				if format.Name != "" || format.Schema != nil || format.Strict != nil || format.Description != "" {
					return nil, errors.New("text.format schema options require type json_schema")
				}
			case "json_schema":
				var schema map[string]json.RawMessage
				if strings.TrimSpace(format.Name) == "" || json.Unmarshal(format.Schema, &schema) != nil || schema == nil {
					return nil, errors.New("text.format json_schema requires a name and an object schema")
				}
			default:
				return nil, fmt.Errorf("unsupported text.format type %q", format.Type)
			}
		}
	}
	declared := make(map[string]bool, len(request.Tools))
	for _, tool := range request.Tools {
		if tool.Type != "function" {
			return nil, fmt.Errorf("tool type %q cannot be represented by the Gemini OpenAI bridge", tool.Type)
		}
		declared[tool.Name] = true
	}
	if len(request.ToolChoice) > 0 && string(request.ToolChoice) != "null" {
		var choice string
		if json.Unmarshal(request.ToolChoice, &choice) == nil {
			switch choice {
			case "auto", "none":
			case "required":
				if len(declared) == 0 {
					return nil, errors.New("tool_choice required needs a declared function tool")
				}
			default:
				return nil, fmt.Errorf("unsupported tool_choice %q", choice)
			}
		} else {
			var named struct {
				Type     string `json:"type"`
				Name     string `json:"name,omitempty"`
				Function *struct {
					Name string `json:"name"`
				} `json:"function,omitempty"`
			}
			if err := decode("tool_choice", &named); err != nil {
				return nil, err
			}
			if named.Function != nil && named.Name != "" && named.Name != named.Function.Name {
				return nil, errors.New("tool_choice contains conflicting function names")
			}
			if named.Function != nil && named.Name == "" {
				named.Name = named.Function.Name
			}
			if named.Type != "function" || !declared[named.Name] {
				return nil, errors.New("tool_choice must name a declared function tool")
			}
			request.ToolChoice, _ = json.Marshal(map[string]string{"type": "function", "name": named.Name})
		}
	}

	controls := make(map[string]json.RawMessage)
	put := func(key string, value any) {
		controls[key], _ = json.Marshal(value)
	}
	if request.ParallelToolCalls != nil {
		put("parallel_tool_calls", request.ParallelToolCalls)
	}
	if protocol == GeminiUpstreamResponses {
		if request.Reasoning != nil {
			controls["reasoning"] = raw["reasoning"]
		}
		if request.Text != nil {
			controls["text"] = raw["text"]
		}
		if len(request.ToolChoice) > 0 {
			controls["tool_choice"] = request.ToolChoice
		}
		if len(request.Tools) > 0 {
			put("tools", request.Tools)
		}
		return controls, nil
	}
	// Reuse the shared protocol mapping for structured outputs and named tools.
	controlRequest := *request
	controlRequest.Input = json.RawMessage(`"controls"`)
	controlRequest.Instructions = ""
	chat, err := apicompat.ResponsesToChatCompletionsRequest(&controlRequest)
	if err != nil {
		return nil, err
	}
	if chat.ReasoningEffort != "" {
		put("reasoning_effort", chat.ReasoningEffort)
	}
	if len(chat.ResponseFormat) > 0 {
		controls["response_format"] = chat.ResponseFormat
	}
	if len(request.ToolChoice) > 0 {
		controls["tool_choice"] = request.ToolChoice
		if len(chat.ToolChoice) > 0 {
			controls["tool_choice"] = chat.ToolChoice
		}
	}
	if len(chat.Tools) > 0 {
		put("tools", chat.Tools)
	}
	return controls, nil
}
