package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/agent/compaction"
	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/common"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// finalSynthesisPlainTextRetryNotice replaces the transcript's tool protocol
// for the one bounded recovery request after a tool-call-only response.
const finalSynthesisPlainTextRetryNotice = "<runtime_event>{\"source\":\"runtime\"," +
	"\"type\":\"final_synthesis_plain_text_retry\",\"message\":\"The previous response returned only a tool " +
	"call and no visible answer. Do not call any tool or emit a function call. Write the final answer now as " +
	"visible plain text using the evidence already returned. Include the latest user corrections and source " +
	"restrictions. Every cause and remedy must explicitly concern the exact defect, condition, or process " +
	"asked about; never equate similar concepts or transfer conclusions from a different one.\"}</runtime_event>"

// finalSynthesisMarkupRetryNotice replaces the transcript's tool protocol for
// the one bounded recovery request after raw tool-call markup was emitted as
// visible answer text.
const finalSynthesisMarkupRetryNotice = "<runtime_event>{\"source\":\"runtime\"," +
	"\"type\":\"final_synthesis_markup_retry\",\"message\":\"The previous response wrote raw tool-call " +
	"serialization such as <tool_call>, <param_key> or <param_value> tags into the visible answer. That is " +
	"internal protocol markup, not an answer. Do not call or emit any tool, and never output tool-call tags. " +
	"Write the final answer now as visible plain text using only the evidence already returned. Include the " +
	"latest user corrections and source restrictions. Use the user's requested language and format.\"}</runtime_event>"

// leakedAnswerFallback is the user-visible reply when a model produced only raw
// tool-call serialization and nothing usable remained after stripping it.
const leakedAnswerFallback = "抱歉，本次回答未能正常生成。请重新提问或重试；若持续出现，请联系管理员。"

// minLeakedAnswerRemainderRunes is the shortest prose left after stripping
// leaked markup that still counts as a substantive answer. Shorter fragments
// ("好的" / "已完成") are replaced by the fallback so the user is not left
// with a broken half-sentence.
const minLeakedAnswerRemainderRunes = 8

// sanitizeLeakedAnswer returns answer text that is safe to show. It reports
// whether raw tool-call markup was found and removed: the complete serialized
// blocks are dropped, and when no substantive prose remains the fallback
// notice takes their place. Ordinary text is returned untouched.
func sanitizeLeakedAnswer(content string) (string, bool) {
	if !agenttools.HasLeakedToolCallMarkup(content) {
		return content, false
	}
	stripped := agenttools.StripLeakedToolCallMarkup(content)
	if utf8.RuneCountInString(stripped) < minLeakedAnswerRemainderRunes {
		return leakedAnswerFallback, true
	}
	return stripped, true
}

// streamFinalAnswerToEventBus streams the final answer generation through EventBus
func (e *AgentEngine) streamFinalAnswerToEventBus(
	ctx context.Context,
	query string,
	state *types.AgentState,
	sessionID string,
	conversation []chat.Message,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	totalToolCalls := countTotalToolCalls(state.RoundSteps)
	logger.Infof(ctx, "[Agent][FinalAnswer] Synthesizing from %d steps, %d tool calls",
		len(state.RoundSteps), totalToolCalls)
	common.PipelineInfo(ctx, "Agent", "final_answer_start", map[string]interface{}{
		"session_id":   sessionID,
		"query":        query,
		"steps":        len(state.RoundSteps),
		"tool_results": totalToolCalls,
	})

	// Reuse the live transcript, including history, images, compaction and steer
	// messages. The first synthesis keeps the provider's tool-result protocol. A
	// bounded plain-text retry may flatten that protocol without mutating this copy.
	messages := append([]chat.Message(nil), conversation...)
	runtimeNotice := "<runtime_event>{\"source\":\"runtime\",\"type\":\"final_synthesis\",\"message\":\"Tool " +
		"execution has ended for this run. Respond to the current task, including the " +
		"latest user corrections and source restrictions in the conversation. Base " +
		"claims on the evidence actually obtained; distinguish completed work from " +
		"remaining work and explain any missing evidence. Use the user's requested " +
		"language and format. Do not claim that an unperformed action succeeded. " +
		"For a question about a named defect, condition, or process, every listed cause and remedy " +
		"must have an explicit evidence link to that exact target. Do not equate similar but distinct " +
		"concepts or transfer conclusions from another defect or condition; state missing evidence " +
		"instead of filling gaps with a merely related document.\"}</runtime_event>"
	if e.finalAnswerNeedsCompaction(messages, runtimeNotice) {
		messages, _ = e.compactFinalAnswerContext(ctx, messages, state.CurrentRound+1,
			runtimeNotice, compaction.ReasonThreshold)
	}

	// Generate a single ID for this entire final answer stream
	answerID := generateEventID("answer")
	logger.Debugf(ctx, "[Agent][FinalAnswer] AnswerID: %s", answerID)
	answerStreamed := false
	providerDone := false
	terminalContent := ""
	splitter := agenttools.NewThinkStreamSplitter()
	resetAnswerAttempt := func() {
		if answerStreamed {
			_ = e.eventBus.Emit(ctx, event.Event{
				ID: answerID, Type: event.EventAgentFinalAnswer, SessionID: sessionID,
				Data: event.AgentFinalAnswerData{Replace: true},
			})
		}
		answerStreamed, providerDone, terminalContent = false, false, ""
		splitter = agenttools.NewThinkStreamSplitter()
	}

	var llmResult *streamLLMResult
	var err error
	// This phase has its own single overflow retry. The last tool results and
	// the tool-free synthesis request differ from the preceding ReAct round.
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		inputTokens := e.finalAnswerInputTokens(messages, runtimeNotice)
		budget := e.clampCompletionBudgetToContext(inputTokens)
		if e.config.MaxContextTokens > 0 && inputTokens+budget > e.config.MaxContextTokens {
			return fmt.Errorf("final answer synthesis cannot fit after compaction: estimated input %d tokens "+
				"plus completion budget %d exceeds context window %d", inputTokens, budget, e.config.MaxContextTokens)
		}
		llmResult, err = e.streamLLMToEventBus(
			ctx,
			messages,
			&chat.ChatOptions{
				RuntimeNotice:       runtimeNotice,
				Temperature:         e.config.Temperature,
				MaxCompletionTokens: budget,
				PromptCacheKey:      sessionID,
				ToolChoice:          "none",
				Thinking:            new(false), // A nil preference can enable the provider's default thinking mode.
			},
			func(chunk *types.StreamResponse, _ string) {
				// Defensive filter: only emit answer content, skip thinking chunks
				if chunk.ResponseType == types.ResponseTypeThinking {
					return
				}
				_, answerContent := splitter.Feed(chunk.Content)
				if splitter.TakeAnswerReset() {
					_ = e.eventBus.Emit(
						ctx,
						event.Event{
							ID: answerID, Type: event.EventAgentFinalAnswer, SessionID: sessionID,
							Data: event.AgentFinalAnswerData{Replace: true},
						},
					)
				}
				if chunk.Done {
					_, tail := splitter.Flush()
					answerContent += tail
					providerDone = true
				}
				// Do not close the answer until the whole stream has succeeded: a
				// later error may require replacing this attempt with a retry.
				if providerDone {
					terminalContent += answerContent
					return
				}
				if answerContent != "" {
					logger.Debugf(ctx, "[Agent][FinalAnswer] Emitting answer chunk: %d chars", len(answerContent))
					_ = e.eventBus.Emit(ctx, event.Event{
						ID:        answerID,
						Type:      event.EventAgentFinalAnswer,
						SessionID: sessionID,
						Data: event.AgentFinalAnswerData{
							Content: answerContent,
						},
					})
					answerStreamed = true
				}
			},
		)
		// A provider can report a full window as a length stop instead of an
		// HTTP/stream error. Reuse the ReAct detector, and account for every
		// measured attempt even when its answer is replaced by recovery.
		overflow := compaction.IsOverflowError(err)
		if llmResult != nil && llmResult.Usage != nil {
			state.TurnUsage.Accumulate(*llmResult.Usage)
			if err == nil && e.responseHitContextLimit(&types.ChatResponse{
				FinishReason: llmResult.FinishReason, Usage: *llmResult.Usage,
			}) {
				overflow = true
				err = fmt.Errorf("final answer synthesis reached the context window: finish=%s prompt=%d completion=%d",
					llmResult.FinishReason, llmResult.Usage.PromptTokens, llmResult.Usage.CompletionTokens)
			}
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		// Some providers still return a tool call despite ToolChoice=none and an
		// empty tool list. Never execute it during synthesis. Retry once with the
		// tool protocol removed from the transcript and an explicit text-only notice.
		//
		// A model can also serialize a tool invocation as visible text
		// ("<tool_call>shell_exec<param_key>...") with no structured call at
		// all. That markup is internal protocol, never an answer, so it gets the
		// same bounded plain-text retry instead of reaching the user.
		if err == nil && attempt == 0 && llmResult != nil {
			leakedMarkup := agenttools.HasLeakedToolCallMarkup(llmResult.Content)
			toolCallOnly := strings.TrimSpace(agenttools.StripThinkBlocks(llmResult.Content)) == "" &&
				len(llmResult.ToolCalls) > 0
			if leakedMarkup || toolCallOnly {
				logger.Warnf(ctx, "[Agent][FinalAnswer] Model returned %d tool call(s) without usable answer "+
					"text (leaked_markup=%t); retrying once with a plain-text transcript",
					len(llmResult.ToolCalls), leakedMarkup)
				common.PipelineWarn(ctx, "Agent", "final_answer_plain_text_retry", map[string]interface{}{
					"session_id":         sessionID,
					"tool_calls":         len(llmResult.ToolCalls),
					"leaked_tool_markup": leakedMarkup,
					"answer_len":         len(llmResult.Content),
				})
				messages = plainTextFinalSynthesisMessages(messages)
				runtimeNotice = finalSynthesisPlainTextRetryNotice
				if leakedMarkup {
					runtimeNotice = finalSynthesisMarkupRetryNotice
				}
				resetAnswerAttempt()
				continue
			}
		}
		if err == nil || attempt == 1 || !overflow {
			break
		}
		logger.Warnf(ctx, "[Agent][FinalAnswer] Context overflow; compacting before one retry: %v", err)
		compacted, changed := e.compactFinalAnswerContext(ctx, messages, state.CurrentRound+1,
			runtimeNotice, compaction.ReasonOverflow)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !changed {
			break // Sending the same rejected context again cannot recover.
		}
		messages = compacted
		resetAnswerAttempt()
	}
	if err != nil {
		logger.Errorf(ctx, "[Agent][FinalAnswer] Final answer generation failed: %v", err)
		common.PipelineError(ctx, "Agent", "final_answer_stream_failed", map[string]interface{}{
			"session_id": sessionID,
			"error":      err.Error(),
		})
		return err
	}
	// Validate the visible answer before publishing a successful terminal event.
	fullAnswer := agenttools.StripThinkBlocks(llmResult.Content)
	if strings.TrimSpace(fullAnswer) == "" {
		return fmt.Errorf("final answer synthesis returned no visible content")
	}
	_, tail := splitter.Flush()
	truncated := isLengthFinishReason(llmResult.FinishReason)
	if cleaned, leaked := sanitizeLeakedAnswer(fullAnswer); leaked {
		// The model streamed raw tool-call markup as the answer, and the
		// bounded retry either was not available or repeated it. Retract what
		// the client already received and publish only the safe text; protocol
		// markup must never be persisted as the turn's answer.
		logger.Warnf(ctx, "[Agent][FinalAnswer] Model emitted raw tool-call markup as answer; "+
			"retracting it (raw=%d chars, safe=%d chars)", len(fullAnswer), len(cleaned))
		common.PipelineWarn(ctx, "Agent", "final_answer_tool_call_markup_retracted", map[string]interface{}{
			"session_id": sessionID,
			"raw_len":    len(fullAnswer),
			"safe_len":   len(cleaned),
		})
		_ = e.eventBus.Emit(ctx, event.Event{
			ID: answerID, Type: event.EventAgentFinalAnswer, SessionID: sessionID,
			Data: event.AgentFinalAnswerData{Replace: true},
		})
		_ = e.eventBus.Emit(ctx, event.Event{
			ID: answerID, Type: event.EventAgentFinalAnswer, SessionID: sessionID,
			Data: event.AgentFinalAnswerData{Content: cleaned, Done: true, Truncated: truncated},
		})
		fullAnswer = cleaned
	} else {
		_ = e.eventBus.Emit(ctx, event.Event{
			ID: answerID, Type: event.EventAgentFinalAnswer, SessionID: sessionID,
			Data: event.AgentFinalAnswerData{Content: terminalContent + tail, Done: true, Truncated: truncated},
		})
	}

	logger.Infof(ctx, "[Agent][FinalAnswer] Final answer generated: %d characters", len(fullAnswer))
	common.PipelineInfo(ctx, "Agent", "final_answer_done", map[string]interface{}{
		"session_id": sessionID,
		"answer_len": len(fullAnswer),
	})
	// History is rebuilt from steps, not live answer events. Record a partial
	// synthesis for every run so reloads and delegated callers retain the cap.
	if truncated {
		state.RoundSteps = append(state.RoundSteps, types.AgentStep{
			Iteration: state.CurrentRound,
			Thought:   fullAnswer, Truncated: true, Timestamp: time.Now(),
		})
	}
	state.FinalAnswer = fullAnswer
	return nil
}

// plainTextFinalSynthesisMessages removes tool-call protocol state for the one
// bounded recovery request. Evidence remains in the transcript as ordinary
// text, while system/user messages and multimodal content are preserved. Every
// message is copied so the caller's conversation can still be persisted intact.
func plainTextFinalSynthesisMessages(conversation []chat.Message) []chat.Message {
	messages := make([]chat.Message, 0, len(conversation))
	for _, original := range conversation {
		message := original
		switch message.Role {
		case "tool":
			toolName := message.Name
			if toolName == "" {
				toolName = "tool"
			}
			message.Role = "user"
			message.Content = "Evidence returned by " + toolName + ":\n" + message.Content
			message.Name = ""
			message.ToolCallID = ""
			message.ToolCalls = nil
		case "assistant":
			message.ToolCalls = nil
			message.ReasoningContent = ""
			message.ReasoningSignature = ""
			message.ReasoningMetadata = nil
			if strings.TrimSpace(message.Content) == "" && len(message.MultiContent) == 0 && len(message.Images) == 0 {
				continue
			}
		}
		messages = append(messages, message)
	}
	return messages
}

// Measure the same handle-encoded conversation sent by streamLLMToEventBus,
// plus the runtime notice appended by the protocol adapter.
func (e *AgentEngine) finalAnswerInputTokens(messages []chat.Message, notice string) int {
	return e.tokenEstimator.EstimateMessages(e.modelContext.EncodeMessages(messages)) +
		e.tokenEstimator.EstimateMessage(&chat.Message{Role: "system", Content: notice})
}

func (e *AgentEngine) finalAnswerInputBudget() int {
	return max(e.config.MaxContextTokens-e.getCompletionTokenBudget()-contextSafetyTokens, 1)
}

func (e *AgentEngine) finalAnswerNeedsCompaction(messages []chat.Message, notice string) bool {
	return e.config.MaxContextTokens > 0 && e.finalAnswerInputTokens(messages, notice) > e.finalAnswerInputBudget()
}

// Reuse normal compaction and checkpoint persistence. A last tool result can
// exceed the entire window on its own; after summarizing older history, trim
// it to the space left by the fixed prompt, notice and completion budget.
func (e *AgentEngine) compactFinalAnswerContext(
	ctx context.Context, messages []chat.Message, round int, notice string, reason compaction.Reason,
) ([]chat.Message, bool) {
	if ctx.Err() != nil || e.config.MaxContextTokens <= 0 {
		return messages, false
	}
	before := e.finalAnswerInputTokens(messages, notice)
	compacted, changed := e.runCompaction(ctx, messages, round, reason)
	if ctx.Err() != nil {
		return messages, false
	}
	inputTokens := e.finalAnswerInputTokens(compacted, notice)
	if inputTokens > e.finalAnswerInputBudget() || (reason == compaction.ReasonOverflow && !changed) {
		toolTokens := 0
		for _, msg := range e.modelContext.EncodeMessages(compacted) {
			if msg.Role == "tool" {
				toolTokens += e.tokenEstimator.EstimateMessage(&msg)
			}
		}
		budget := min(toolResultBudget(e.config.MaxContextTokens),
			max(e.finalAnswerInputBudget()-(inputTokens-toolTokens), 1))
		var trimmed bool
		compacted, trimmed = trimToolResultsToBudget(compacted, e.tokenEstimator, budget)
		if trimmed {
			e.contextRewrites++
			logger.Infof(ctx, "[Agent][FinalAnswer] Trimmed tool results to %d tokens", budget)
		}
	}
	return compacted, e.finalAnswerInputTokens(compacted, notice) < before
}

// fallbackAnswerNotice is the user-visible notice published when an upstream
// failure leaves the turn without any answer text. The common cause is a 429 or
// a timeout on the first round: nothing was streamed, and the caller persists
// whatever state.FinalAnswer holds, so an empty one becomes a blank reply.
const fallbackAnswerNotice = "抱歉，本次回答未能生成。模型服务暂时不可用或请求被限流，请稍后重试；若持续出现，请检查模型服务配置。"

// handleMaxIterations generates a final answer when the agent loop exhausted all iterations
// without the LLM producing a natural stop. Completion still persists the
// fallback and prior steps on failure, while the error remains observable.
func (e *AgentEngine) handleMaxIterations(
	ctx context.Context, query string, state *types.AgentState, sessionID string, messages []chat.Message,
) error {
	logger.Info(ctx, "Reached max iterations, generating final answer")
	common.PipelineWarn(ctx, "Agent", "max_iterations_reached", map[string]interface{}{
		"iterations": state.CurrentRound,
		"max":        e.config.MaxIterations,
	})

	// Stream final answer generation through EventBus
	if err := e.streamFinalAnswerToEventBus(ctx, query, state, sessionID, messages); err != nil {
		logger.Errorf(ctx, "Failed to synthesize final answer: %v", err)
		common.PipelineError(ctx, "Agent", "final_answer_failed", map[string]interface{}{
			"error": err.Error(),
		})
		state.FinalAnswer = fallbackAnswerNotice
		state.IsComplete = true
		return fmt.Errorf("failed to synthesize final answer after max iterations: %w", err)
	}
	state.IsComplete = true
	return nil
}

// emitCompletionEvent emits the EventAgentComplete event with execution summary.
func (e *AgentEngine) emitCompletionEvent(
	ctx context.Context, state *types.AgentState, sessionID, messageID string, startTime time.Time,
) {
	steps := state.RoundSteps
	if state.SuspendedStep != nil {
		steps = append(append([]types.AgentStep(nil), steps...), *state.SuspendedStep)
	}
	seen := e.takeBackgroundSeen()
	if len(state.PendingSteerMessages) > 0 || len(state.PendingBackground) > 0 || len(seen) > 0 {
		// A stop or model failure can arrive after delivery but before the next
		// response exists. Preserve that boundary without inventing an answer.
		steps = append(append([]types.AgentStep(nil), steps...), types.AgentStep{
			Iteration:            state.CurrentRound,
			UserMessagesBefore:   state.PendingSteerMessages,
			BackgroundInjections: state.PendingBackground,
			BackgroundSeenIDs:    seen,
		})
	}
	// Convert knowledge refs to interface{} slice for event data
	knowledgeRefsInterface := make([]interface{}, 0, len(state.KnowledgeRefs))
	for _, ref := range state.KnowledgeRefs {
		knowledgeRefsInterface = append(knowledgeRefsInterface, ref)
	}

	data := event.AgentCompleteData{
		Artifacts:       e.collaborationArtifacts(),
		FinalAnswer:     state.FinalAnswer,
		KnowledgeRefs:   knowledgeRefsInterface,
		AgentSteps:      steps,
		Usage:           turnUsage(state),
		TotalSteps:      len(state.RoundSteps),
		TotalDurationMs: time.Since(startTime).Milliseconds(),
		MessageID:       messageID, // Include message ID for proper message update
	}
	// The turn's usage is aggregated only from calls made through this chat
	// model (each round and the final answer), so it is the model the usage
	// belongs to. The message row keeps the requested binding, which can differ
	// when a request override falls back to the agent's model.
	if e.chatModel != nil {
		data.ModelID = e.chatModel.GetModelID()
	}
	if state.Suspended != nil {
		data.Suspended = state.Suspended
	}
	e.eventBus.Emit(ctx, event.Event{
		ID:        generateEventID("complete"),
		Type:      event.EventAgentComplete,
		SessionID: sessionID,
		Data:      data,
	})

	logger.Infof(ctx, "Agent execution completed in %d rounds", state.CurrentRound)
}

// turnUsage returns the turn's aggregated LLM usage, or nil when no round
// reported usage so the field stays absent from the completion event and the
// persisted message alike.
func turnUsage(state *types.AgentState) *types.TokenUsage {
	// A token scale is worth persisting on its own: the next turn's history
	// loading is calibrated by it even when this provider reported no total.
	if state == nil || (state.TurnUsage.TotalTokens == 0 && state.TurnUsage.ContextTokenScale <= 0) {
		return nil
	}
	usage := state.TurnUsage
	return &usage
}
