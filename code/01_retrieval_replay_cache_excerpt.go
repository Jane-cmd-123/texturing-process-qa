// 摘自 knowledge/internal/agent/act.go（基于 Tencent WeKnora 二次开发）
// 模块：ReAct 工具调用循环 —— 同参检索复用 / per-turn replay cache
//
// 解决的问题：模型在同一轮问答中经常用完全相同的参数反复调用 search_knowledge，
// 每次都要重新做一次完整混合检索 + Rerank，既拖慢回答，也让上下文不断膨胀。
// 处理方式：仅对只读检索类工具缓存"本轮已成功执行"的结果；同一轮内再次出现
// 完全一致的调用时直接回放缓存，并由检索提示单例告知模型不要重复检索。
// 实测（2026-12-12，同一 DTY 毛丝问题）：30 轮 → 11 轮，实际检索 30 次 → 3 次，
// 总耗时 2m16s → 32.43s，最终整理 prompt 152,606 → 62,949 tokens。

// 只读检索工具允许回放；写操作、shell、实时网页抓取必须真实执行。
var replayableToolNames = map[string]bool{
	agenttools.ToolSearchKnowledge:     true,
	agenttools.ToolQueryKnowledgeGraph: true,
	agenttools.ToolListDocuments:       true,
}

// maxReplayedResults bounds the per-turn replay cache. One entry holds a single
// tool result (about 10 chunks for a search), so 64 entries stay small.
const maxReplayedResults = 64

func replaySignature(name string, args map[string]any) (string, bool) {
	if !replayableToolNames[name] {
		return "", false
	}
	// encoding/json sorts map keys, so the same call signs identically however
	// the model orders its arguments.
	raw, err := json.Marshal(args)
	if err != nil {
		return "", false
	}
	return name + "\x00" + string(raw), true
}

func (e *AgentEngine) rememberReplayableResult(name string, args map[string]any, result *types.ToolResult) {
	sig, ok := replaySignature(name, args)
	if !ok || result == nil || !result.Success {
		return
	}
	e.replayMu.Lock()
	defer e.replayMu.Unlock()
	if e.replayedToolResults == nil {
		e.replayedToolResults = make(map[string]*types.ToolResult)
	}
	if len(e.replayedToolResults) >= maxReplayedResults {
		return
	}
	e.replayedToolResults[sig] = result
}

// replayCachedResult returns a copy of an earlier identical result, or nil when
// this turn has not run that exact call yet.
func (e *AgentEngine) replayCachedResult(name string, args map[string]any) *types.ToolResult {
	sig, ok := replaySignature(name, args)
	if !ok {
		return nil
	}
	e.replayMu.Lock()
	defer e.replayMu.Unlock()
	cached := e.replayedToolResults[sig]
	if cached == nil {
		return nil
	}
	e.replayedThisRound++
	replayed := *cached
	return &replayed
}

// —— 调用点（工具执行前）——
// if cached := e.replayCachedResult(tc.Function.Name, args); cached != nil {
//     logger.Warnf(ctx, "%s Identical %s arguments already ran this turn; replaying cached result",
//         toolTag, tc.Function.Name)
//     common.PipelineWarn(ctx, "Agent", "tool_call_replayed", map[string]interface{}{
//         "iteration": iteration, "round": round, "tool": executionName,
//     })
//     return types.ToolCall{Target: target, ID: tc.ID, Name: tc.Function.Name,
//         Args: args, Result: cached, ProviderMetadata: tc.ProviderMetadata}
// }