// ============================================================================
// 代码摘录：带引用的答案生成与可靠性约束（finalize.go）
// 源文件：knowledge/internal/agent/finalize.go（全文约 490 行）
// 说明：
//   · 基于 Tencent WeKnora（MIT）二次开发；本文件为节选，聚焦“模型只返回
//     工具调用 / 泄漏工具标记 → 有界纯文本恢复”的可靠性逻辑。
//   · 非完整文件，单独提取供阅读，不可直接编译。
// ============================================================================
package agent

// ---------------------------------------------------------------------------
// 节选一：最终整理阶段的单次纯文本恢复（源文件 L203–L233）
// 背景：部分模型即使 ToolChoice=none、工具列表为空，仍会只返回 tool_call，
//       或把 <tool_call> 标签当正文输出。此处最多重试一次，且移除工具协议。
// ---------------------------------------------------------------------------

/*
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
*/

// ---------------------------------------------------------------------------
// 节选二：把工具协议“摊平”为普通文本消息（源文件 L309–L340）
// 目的：保留证据内容、系统引用规则、用户最新纠正与多模态字段，仅去掉
//       tool_call 协议状态；每个 message 都复制后再改，调用方原始会话不被污染。
// ---------------------------------------------------------------------------

func plainTextFinalSynthesisMessages(conversation []chat.Message) []chat.Message {
	messages := make([]chat.Message, 0, len(conversation))
	for _, original := range conversation {
		message := original
		switch message.Role {
		case "tool":
			// 工具结果转为普通 user 文本证据，模型无需再理解 tool 协议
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
			// 去掉历史工具调用与推理字段；空内容的 assistant 消息直接丢弃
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

// ---------------------------------------------------------------------------
// 节选三：答案泄漏兜底（源文件 L48–L61）
// 若模型把 <tool_call> 等内部协议标记写进正文，则剥离后重发；剩余正文不足
// minLeakedAnswerRemainderRunes（8 个字符）时用友好提示替换，避免半截话。
// ---------------------------------------------------------------------------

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