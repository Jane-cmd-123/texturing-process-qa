// ============================================================================
// 代码摘录：Wiki 结构化知识抽取（wiki_ingest_structured.go）
// 源文件：knowledge/internal/application/service/wiki_ingest_structured.go
// 说明：
//   · 基于 Tencent WeKnora（MIT）二次开发；本文件为节选，聚焦两处容错设计：
//     ① JSON 非法转义确定性修复；② 初次抽取与修复各自独立的超时预算。
//   · 非完整文件，单独提取供阅读，不可直接编译。
// ============================================================================
package service

// ---------------------------------------------------------------------------
// 节选一：LLM 返回 JSON 的解析与“只修转义”的确定性修复（源文件 L218–L242）
// 背景：MinerU 解析出的 LaTeX（如 $\mu \mathrm{C} / \mathrm{OS}-\mathrm{II}$）
//       被模型原样抄进 evidence 引文，单反斜杠 \m / \m 不是合法 JSON 转义。
//       这里仅把非法反斜杠双写后重试一次，绝不补括号、不去尾逗号——
//       被截断的输出仍按失败处理，继续走“分批二分”路径。
// ---------------------------------------------------------------------------

func parseStructuredExtractionMode(raw string, allowEmpty bool) (*structuredExtractionOutput, error) {
	var out structuredExtractionOutput
	if err := common.ParseLLMJsonResponse(raw, &out); err != nil {
		if repaired := tools.RepairInvalidEscapes(raw); repaired != raw {
			var retry structuredExtractionOutput
			if retryErr := common.ParseLLMJsonResponse(repaired, &retry); retryErr == nil {
				out = retry
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if !allowEmpty && (len(out.Segments) == 0 || len(out.Terms) == 0 || len(out.Facts)+len(out.Assertions) == 0) {
		return nil, errors.New("structured extraction contains no segments, terms, facts or assertions")
	}
	out.appendStructuredFactCandidates()
	return &out, nil
}

// ---------------------------------------------------------------------------
// 节选二：单批抽取 + 独立 deadline 的 repair（源文件 L290–L332）
// 长文档按批并发抽取后合并；每批失败才触发 repair，且 repair 有自己独立的
// 超时预算——慢的初次回答不会把修复调用的时间耗尽。
// ---------------------------------------------------------------------------

func (s *wikiIngestService) extractStructuredCandidate(
	ctx context.Context, chatModel chat.Chat, baseData map[string]string, chunks []*types.Chunk,
	maxTokens int, allowEmpty bool, callTimeout time.Duration,
) (*structuredExtractionOutput, string, error) {
	data := make(map[string]string, len(baseData)+1)
	for key, value := range baseData {
		data[key] = value
	}
	data["Document"] = structuredDocumentPrompt(chunks)

	call := func(promptTpl string, data map[string]string) (wikiTemplateResult, error) {
		callCtx := ctx
		cancel := func() {}
		if callTimeout > 0 {
			// 每次 LLM 调用都受独立超时约束，避免挂起连接长期占用 worker
			callCtx, cancel = context.WithTimeout(ctx, callTimeout)
		}
		defer cancel()
		return s.generateWithTemplateResultMaxTokens(callCtx, chatModel, promptTpl, data, maxTokens)
	}

	result, err := call(structuredWikiExtractionPrompt, data)
	if err != nil {
		return nil, "", err
	}
	raw := result.Content
	rawEvidence := raw
	out, parseErr := parseStructuredExtractionMode(raw, allowEmpty)
	truncated := isLengthStopFinishReason(result.FinishReason)
	if parseErr != nil {
		// 只修当前批；repair 期限独立于初次抽取
		repaired, repairErr := call(structuredWikiRepairPrompt, map[string]string{"RawResponse": raw})
		if repairErr == nil {
			rawEvidence += "\n\n--- repair ---\n" + repaired.Content
			out, parseErr = parseStructuredExtractionMode(repaired.Content, allowEmpty)
			truncated = truncated || isLengthStopFinishReason(repaired.FinishReason)
		} else {
			parseErr = fmt.Errorf("%v; repair: %w", parseErr, repairErr)
		}
	}
	if parseErr != nil && truncated {
		// 标记为截断类失败：上层据此对失败批做二分拆分
		parseErr = fmt.Errorf("%w: %v", errStructuredExtractionTruncated, parseErr)
	}
	return out, rawEvidence, parseErr
}

/* ...（省略：namespaceStructuredExtraction 为每批局部 key 加前缀，合并后统一校验与发布）... */