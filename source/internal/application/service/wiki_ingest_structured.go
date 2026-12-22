package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/common"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/google/uuid"
)

const (
	// A structured batch carries evidence quotes as well as facts, so keep its
	// output budget independent from the large whole-document/wiki-page budget.
	structuredWikiBatchMaxTokens = 8192
	structuredWikiBatchTimeout   = 5 * time.Minute
)

const structuredWikiExtractionPrompt = `你是知识抽取器，不撰写百科，不补充常识。只从给定分块中抽取有明确原文证据的事实。
当前主文章标题：{{.DocumentTitle}}
术语类型仅可使用：machine（具体设备）、component（设备部件）、parameter（工艺参数）、defect（质量缺陷/故障现象）、process（工艺过程）、method（方法/措施）、material（材料）、fiber（纤维品种）、organization（组织）、concept（其他实质概念）。
要求：
1. 优先抽取加弹机、DTY／POY、工艺参数、质量缺陷、故障、改造措施和效果。一般性 ARM、嵌入式系统、现场总线、以太网或计算机组成教材背景不得展开成术语和事实；仅保留原文明确用于当前加弹电控网关且与结构、通信或改造直接相关的知识。
2. 中文摘要与英文摘要表达同一内容时只抽一次，不因语言不同重复生成术语或事实；英文摘要仅补充中文摘要没有且符合上述范围的独有事实。
3. 学位声明、原创性声明、授权页、版权页不抽取。没有符合范围的实质知识时，terms、facts、assertions、alias_candidates 均可为空，不得为凑数量输出通用教材词条、裸名称或弱相关事实。
4. 先按文章边界划分 segments。is_main=true 只用于当前主文章；杂志同页或同分块中的相邻文章单独分段且 is_main=false。每条事实必须属于一个 segment，证据分块必须列在该 segment 的 chunk_ids 中。
5. 每个候选先经过知识准入，admission_role 仅可填：entry（有独立知识价值的条目）、attribute（术语属性）、case（具体案例）、auxiliary（辅助方法/支撑知识）、evidence（图号/表号/证据附件）、discard（丢弃）。图号、表号、章节编号、裸参数值、普通描述短语、仅提及而无有效事实的名称不得成为 entry。
6. knowledge_class 仅可填 general/specific/auxiliary。只有不依赖特定产品、机型、实验或改造条件的知识才是 general；单篇实验参数、设备改造、应用效果和具体机型一律 specific；复合形法、有限元仿真、项目法管理等默认 auxiliary。
7. 优先输出 facts 事实卡，不要为了形成三元组而硬凑关系。fact_type 仅可填：case_fact（缺陷表现、参数、改造规模或结果）、modification_case（改造对象及一个措施或效果）、causal_chain（原文明确给出的有序因果过程）。每个措施、效果和参数分别输出一张事实卡，不得用一条引文给整个改造案例的所有内容背书。
8. 事实卡先复制 evidence_quote，再填写其他字段。evidence_quote 必须是一个分块中的连续原文，statement 只概括该引文明确支持的内容，不添加常识、行业推广或引文之外的数值。subject_key 必须在 terms 中声明且是引文实际描述的对象。case_role 可填 symptom、parameter、context、measure、result、process。knowledge_scope 仅可填 general/case/auxiliary；涉及特定机型、单篇试验或改造时必须填 case，适用条件放 qualifiers。
9. 程序会根据引文定位真实 chunk，但仍应复制分块中的真实 chunk_id，不得凭记忆补写 UUID。参数值、单位、机型、部位和条件分别填写，不确定就留空。value_number 只能是一个 JSON 数字或 null，不得写成对象或数组；多个数值保留在 statement 和 qualifiers 中。
10. assertions 只用于原文明确支持的关系，可以为空。每个 subject_key/object_key 必须在 terms 中声明。谓词仅可使用 description、has_component、has_parameter、causes、improved_by、uses、part_of、applies_to。causes 的主体是实际原因、客体是受影响对象或缺陷，引文必须有因果表述并同时支撑主客体；has_component 的引文必须同时出现设备和部件；has_parameter 的客体必须是引文中实际出现的参数或数量所属对象；improved_by 的客体只能是引文中明确实施改造／优化的措施或对象，不能填改进后的指标，也不能把“压辊整修夹具”简写为“压辊”。引文只是逐字存在但不能证明关系时，不得输出该断言，可以改为事实卡。
11. 别名、缩写、格式变体和上下位关系只写入 alias_candidates 供审核，不得仅因名称相似合并。SDS900 与 SDS900A 是不同型号；POY/POY 原丝/POY 纱须依据原文区分同义或上下位。alias_candidates 也必须提供逐字证据。
12. 只输出一个 JSON 对象，不要 Markdown，不要解释。

已有规范术语（优先按原名对齐，不得仅凭相似名称合并）：
{{.ExistingTerms}}

用户附加抽取要求：
{{.CustomInstructions}}

分块原文：
{{.Document}}

输出 schema：
{
  "segments": [{"key":"s1","title":"主文章标题","is_main":true,"chunk_ids":["真实chunk_id"]}],
  "terms": [{"key":"t1","name":"规范名称","type":"component","admission_role":"case","knowledge_class":"specific","aliases":[],"parent_key":""}],
  "facts": [{"evidence_quote":"连续原文","chunk_id":"真实chunk_id","segment_key":"s1","subject_key":"t1","fact_type":"case_fact","case_role":"result","statement":"引文支持的一条事实","value_number":null,"unit":"","knowledge_scope":"case","qualifiers":{}}],
  "assertions": [{"subject_key":"t1","predicate":"description","object_key":"","value_text":"","value_number":null,"unit":"","knowledge_scope":"case","qualifiers":{},"segment_key":"s1","chunk_id":"","evidence_quote":""}],
  "alias_candidates": [{"source_key":"t1","target_name":"候选规范名","relation":"alias|abbreviation|format_variant|broader","chunk_id":"","evidence_quote":""}]
}`

const structuredWikiRepairPrompt = `上一次抽取结果不是合法 JSON。请只修复 JSON 语法和 schema，不增加、删除或推断事实，不输出 Markdown。value_number 只能是一个 JSON 数字或 null，不得写成对象或数组；无法确定时填 null，原数值保留在 statement 和 qualifiers 中。facts 和 assertions 的 knowledge_scope 只能填 general/case/auxiliary，不得填 specific；specific 仅用于 terms 的 knowledge_class。
schema：{"segments":[{"key":"s1","title":"","is_main":true,"chunk_ids":[]}],"terms":[{"key":"t1","name":"","type":"component","admission_role":"case","knowledge_class":"specific","aliases":[],"parent_key":""}],"facts":[{"evidence_quote":"","chunk_id":"","segment_key":"s1","subject_key":"t1","fact_type":"case_fact","case_role":"result","statement":"","value_number":null,"unit":"","knowledge_scope":"case","qualifiers":{}}],"assertions":[{"subject_key":"t1","predicate":"","object_key":"","value_text":"","value_number":null,"unit":"","knowledge_scope":"case","qualifiers":{},"segment_key":"s1","chunk_id":"","evidence_quote":""}],"alias_candidates":[{"source_key":"t1","target_name":"","relation":"alias","chunk_id":"","evidence_quote":""}]}
原始回复：
{{.RawResponse}}`

type structuredSegmentCandidate struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	IsMain   bool     `json:"is_main"`
	ChunkIDs []string `json:"chunk_ids"`
}

type structuredTermCandidate struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	AdmissionRole  string   `json:"admission_role"`
	KnowledgeClass string   `json:"knowledge_class"`
	Aliases        []string `json:"aliases"`
	ParentKey      string   `json:"parent_key"`
}

type structuredAssertionCandidate struct {
	SubjectKey     string         `json:"subject_key"`
	Predicate      string         `json:"predicate"`
	ObjectKey      string         `json:"object_key"`
	ValueText      string         `json:"value_text"`
	ValueNumber    *float64       `json:"value_number"`
	Unit           string         `json:"unit"`
	Qualifiers     map[string]any `json:"qualifiers"`
	KnowledgeScope string         `json:"knowledge_scope"`
	SegmentKey     string         `json:"segment_key"`
	ChunkID        string         `json:"chunk_id"`
	EvidenceQuote  string         `json:"evidence_quote"`
}

type structuredFactCandidate struct {
	EvidenceQuote  string         `json:"evidence_quote"`
	ChunkID        string         `json:"chunk_id"`
	SegmentKey     string         `json:"segment_key"`
	SubjectKey     string         `json:"subject_key"`
	FactType       string         `json:"fact_type"`
	CaseRole       string         `json:"case_role"`
	Statement      string         `json:"statement"`
	ValueNumber    *float64       `json:"value_number"`
	Unit           string         `json:"unit"`
	KnowledgeScope string         `json:"knowledge_scope"`
	Qualifiers     map[string]any `json:"qualifiers"`
}

// structuredOptionalNumber accepts a scalar JSON number (or numeric string).
// A model occasionally wraps values in an object even after JSON repair; that
// object is not a reliable scalar, so keep the source fact but leave the number
// empty instead of discarding the whole extraction.
func structuredOptionalNumber(raw json.RawMessage) *float64 {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return nil
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err == nil {
		return &value
	}
	var quoted string
	if err := json.Unmarshal(raw, &quoted); err == nil {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(quoted), 64); err == nil {
			return &parsed
		}
	}
	return nil
}

func (candidate *structuredAssertionCandidate) UnmarshalJSON(data []byte) error {
	type candidateAlias structuredAssertionCandidate
	decoded := struct {
		*candidateAlias
		ValueNumber json.RawMessage `json:"value_number"`
	}{candidateAlias: (*candidateAlias)(candidate)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	candidate.ValueNumber = structuredOptionalNumber(decoded.ValueNumber)
	return nil
}

func (candidate *structuredFactCandidate) UnmarshalJSON(data []byte) error {
	type candidateAlias structuredFactCandidate
	decoded := struct {
		*candidateAlias
		ValueNumber json.RawMessage `json:"value_number"`
	}{candidateAlias: (*candidateAlias)(candidate)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	candidate.ValueNumber = structuredOptionalNumber(decoded.ValueNumber)
	return nil
}

type structuredAliasCandidate struct {
	SourceKey     string `json:"source_key"`
	TargetName    string `json:"target_name"`
	Relation      string `json:"relation"`
	ChunkID       string `json:"chunk_id"`
	EvidenceQuote string `json:"evidence_quote"`
}

type structuredExtractionOutput struct {
	Segments        []structuredSegmentCandidate   `json:"segments"`
	Terms           []structuredTermCandidate      `json:"terms"`
	Facts           []structuredFactCandidate      `json:"facts"`
	Assertions      []structuredAssertionCandidate `json:"assertions"`
	AliasCandidates []structuredAliasCandidate     `json:"alias_candidates"`
}

var structuredTermTypes = map[string]struct{}{
	"machine": {}, "component": {}, "parameter": {}, "defect": {}, "process": {},
	"method": {}, "material": {}, "fiber": {}, "organization": {}, "concept": {},
}

func structuredSourceHash(chunks []*types.Chunk) string {
	h := sha256.New()
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00%s\x00", chunk.ID, chunk.ContentRevision, chunk.Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func structuredDocumentPrompt(chunks []*types.Chunk) string {
	var b strings.Builder
	remaining := maxContentForWiki
	for _, chunk := range chunks {
		if chunk == nil || strings.TrimSpace(chunk.Content) == "" || remaining <= 0 {
			continue
		}
		content := strings.TrimSpace(chunk.Content)
		if utf8.RuneCountInString(content) > remaining {
			content = string([]rune(content)[:remaining])
		}
		remaining -= utf8.RuneCountInString(content)
		fmt.Fprintf(&b, "\n<chunk id=\"%s\">\n%s\n</chunk>\n", chunk.ID, content)
	}
	return b.String()
}

func parseStructuredExtraction(raw string) (*structuredExtractionOutput, error) {
	return parseStructuredExtractionMode(raw, false)
}

func parseStructuredExtractionMode(raw string, allowEmpty bool) (*structuredExtractionOutput, error) {
	var out structuredExtractionOutput
	if err := common.ParseLLMJsonResponse(raw, &out); err != nil {
		// Models copy MinerU LaTeX (e.g. `$\mu \mathrm{C} / \mathrm{OS}-\mathrm{II}$`)
		// verbatim into evidence quotes, leaving invalid JSON escapes such as
		// `\m`. Deterministically double those backslashes and retry once.
		// Escape-only repair: never balance brackets here, so a truncated
		// payload still fails and keeps driving the batch bisection path.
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

// namespaceStructuredExtraction makes model-local keys unique before batches
// are merged. Facts have already been converted to assertions by the parser;
// merging must never run that conversion a second time.
func namespaceStructuredExtraction(out *structuredExtractionOutput, prefix string) {
	if out == nil {
		return
	}
	key := func(value string) string {
		value = strings.TrimSpace(value)
		if value == "" {
			return ""
		}
		return prefix + value
	}
	for i := range out.Segments {
		out.Segments[i].Key = key(out.Segments[i].Key)
	}
	for i := range out.Terms {
		out.Terms[i].Key = key(out.Terms[i].Key)
		out.Terms[i].ParentKey = key(out.Terms[i].ParentKey)
	}
	for i := range out.Facts {
		out.Facts[i].SegmentKey = key(out.Facts[i].SegmentKey)
		out.Facts[i].SubjectKey = key(out.Facts[i].SubjectKey)
	}
	for i := range out.Assertions {
		out.Assertions[i].SegmentKey = key(out.Assertions[i].SegmentKey)
		out.Assertions[i].SubjectKey = key(out.Assertions[i].SubjectKey)
		out.Assertions[i].ObjectKey = key(out.Assertions[i].ObjectKey)
	}
	for i := range out.AliasCandidates {
		out.AliasCandidates[i].SourceKey = key(out.AliasCandidates[i].SourceKey)
	}
}

func appendStructuredExtraction(dst, src *structuredExtractionOutput) {
	if dst == nil || src == nil {
		return
	}
	dst.Segments = append(dst.Segments, src.Segments...)
	dst.Terms = append(dst.Terms, src.Terms...)
	dst.Facts = append(dst.Facts, src.Facts...)
	dst.Assertions = append(dst.Assertions, src.Assertions...)
	dst.AliasCandidates = append(dst.AliasCandidates, src.AliasCandidates...)
}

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
		// Repair only this batch. Its deadline is independent from the initial
		// extraction, so a slow first answer cannot leave repair with no time.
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
		parseErr = fmt.Errorf("%w: %v", errStructuredExtractionTruncated, parseErr)
	}
	return out, rawEvidence, parseErr
}

func (s *wikiIngestService) extractStructuredDocument(
	ctx context.Context, chatModel chat.Chat, payload WikiIngestPayload, op WikiPendingOp,
	chunks []*types.Chunk, docTitle string, batchCtx *WikiBatchContext, task *types.StructuredGenerationTask,
	wikiSpan *Span,
) (*interfaces.StructuredDocumentReplacement, error) {
	terms, _, err := s.structuredRepo.LoadKnowledgeBase(ctx, payload.KnowledgeBaseID)
	if err != nil {
		return nil, err
	}
	existingLines := make([]string, 0, len(terms))
	for _, term := range terms {
		if term.Status != types.StructuredStatusArchived {
			existingLines = append(existingLines, fmt.Sprintf("- %s [%s]", term.CanonicalName, term.TermType))
		}
		if len(existingLines) >= 300 {
			break
		}
	}
	baseData := map[string]string{
		"DocumentTitle":      docTitle,
		"ExistingTerms":      strings.Join(existingLines, "\n"),
		"CustomInstructions": batchCtx.ExtractionInstructions,
		"InstructionScope":   "wiki_extraction",
	}
	fail := func(failure error) (*interfaces.StructuredDocumentReplacement, error) {
		task.Status = "failed"
		task.ErrorMessage = failure.Error()
		_ = s.structuredRepo.SaveTask(ctx, task)
		return nil, failure
	}

	batches := splitChunksIntoCitationBatches(chunks)
	if len(batches) <= 1 {
		// Keep the established whole-document behaviour for short documents,
		// including OCR chunks and the original completion budget.
		out, raw, extractErr := s.extractStructuredCandidate(
			ctx, chatModel, baseData, chunks, wikiLLMMaxTokens, false, 0,
		)
		task.RawResponse = raw
		if extractErr != nil {
			return fail(extractErr)
		}
		return s.validateStructuredExtraction(ctx, payload, op, chunks, task, out, terms)
	}

	merged, extractErr := s.extractStructuredBatches(
		ctx, chatModel, baseData, op, batches, task, wikiSpan,
	)
	if extractErr != nil {
		return fail(extractErr)
	}
	return s.validateStructuredExtraction(ctx, payload, op, chunks, task, merged, terms)
}

func (s *wikiIngestService) validateStructuredExtractionBeforeAdmission(
	ctx context.Context, payload WikiIngestPayload, op WikiPendingOp, chunks []*types.Chunk,
	task *types.StructuredGenerationTask, out *structuredExtractionOutput,
	existing []*types.StructuredTerm,
) (*interfaces.StructuredDocumentReplacement, error) {
	now := time.Now()
	byNormalized := make(map[string]*types.StructuredTerm, len(existing))
	for _, term := range existing {
		byNormalized[types.NormalizeStructuredTermName(term.CanonicalName)] = term
	}
	byKey := make(map[string]*types.StructuredTerm, len(out.Terms))
	orderedTerms := make([]*types.StructuredTerm, 0, len(out.Terms))
	keyConflict := make(map[string]string)
	for _, candidate := range out.Terms {
		key := strings.TrimSpace(candidate.Key)
		name := strings.TrimSpace(candidate.Name)
		normalized := types.NormalizeStructuredTermName(name)
		if key == "" || name == "" || normalized == "" {
			continue
		}
		if _, duplicate := byKey[key]; duplicate {
			keyConflict[key] = "duplicate term key"
			continue
		}
		termType := strings.ToLower(strings.TrimSpace(candidate.Type))
		if _, ok := structuredTermTypes[termType]; !ok {
			keyConflict[key] = "unsupported term type"
			continue
		}
		term := byNormalized[normalized]
		if term != nil && term.TermType != termType {
			byKey[key] = term
			keyConflict[key] = fmt.Sprintf("identity type conflict: stored=%s candidate=%s", term.TermType, termType)
			continue
		}
		if term == nil {
			term = &types.StructuredTerm{
				ID: uuid.NewString(), TenantID: payload.TenantID, KnowledgeBaseID: payload.KnowledgeBaseID,
				CanonicalName: name, NormalizedName: normalized, TermType: termType,
				Status: types.StructuredStatusPublished, CreatedAt: now,
			}
			byNormalized[normalized] = term
		}
		term.CanonicalName = name
		term.Aliases = dedupStrings(append(append(types.StringArray(nil), term.Aliases...), candidate.Aliases...))
		term.Status = types.StructuredStatusPublished
		term.ReviewReason = ""
		term.UpdatedAt = now
		byKey[key] = term
		orderedTerms = append(orderedTerms, term)
	}
	for _, candidate := range out.Terms {
		term := byKey[candidate.Key]
		if term == nil || candidate.ParentKey == "" {
			continue
		}
		if parent := byKey[candidate.ParentKey]; parent != nil && parent.ID != term.ID {
			term.ParentID = parent.ID
		}
	}

	chunkByID := make(map[string]*types.Chunk, len(chunks))
	for _, chunk := range chunks {
		if chunk != nil {
			chunkByID[chunk.ID] = chunk
		}
	}
	assertions := make([]*types.StructuredAssertion, 0, len(out.Assertions))
	stats := types.JSONMap{"candidates": len(out.Assertions)}
	published, pending, rejected := 0, 0, 0
	for _, candidate := range out.Assertions {
		subject := byKey[strings.TrimSpace(candidate.SubjectKey)]
		if subject == nil {
			rejected++
			continue
		}
		a := &types.StructuredAssertion{
			ID: uuid.NewString(), TenantID: payload.TenantID, KnowledgeBaseID: payload.KnowledgeBaseID,
			TaskID: task.ID, SubjectTermID: subject.ID, Predicate: strings.TrimSpace(candidate.Predicate),
			ValueText: strings.TrimSpace(candidate.ValueText), ValueNumber: candidate.ValueNumber,
			Unit: strings.TrimSpace(candidate.Unit), Qualifiers: types.JSONMap(candidate.Qualifiers),
			KnowledgeID: op.KnowledgeID, ChunkID: strings.TrimSpace(candidate.ChunkID),
			EvidenceQuote: strings.TrimSpace(candidate.EvidenceQuote), SourceHash: task.SourceHash,
			Status: types.StructuredStatusPublished, CreatedAt: now, UpdatedAt: now,
		}
		if object := byKey[strings.TrimSpace(candidate.ObjectKey)]; object != nil {
			a.ObjectTermID = object.ID
		}
		var rejection string
		switch {
		case keyConflict[candidate.SubjectKey] != "":
			a.Status = types.StructuredStatusPending
			a.ReviewReason = keyConflict[candidate.SubjectKey]
		case a.Predicate == "" || len([]rune(a.Predicate)) > 96:
			rejection = "missing or invalid predicate"
		case a.ObjectTermID == "" && a.ValueText == "" && a.ValueNumber == nil:
			rejection = "assertion has no object or value"
		case a.ChunkID == "" || chunkByID[a.ChunkID] == nil:
			rejection = "unknown chunk_id"
		case a.EvidenceQuote == "":
			rejection = "missing evidence quote"
		case !strings.Contains(chunkByID[a.ChunkID].Content, a.EvidenceQuote):
			rejection = "evidence quote is not verbatim in the cited chunk"
		}
		if rejection != "" {
			a.Status = types.StructuredStatusRejected
			a.ReviewReason = rejection
		}
		hashInput, _ := json.Marshal(struct {
			Subject, Predicate, Object, Value, Knowledge, Chunk, Quote string
			Number                                                     *float64
			Unit                                                       string
		}{a.SubjectTermID, a.Predicate, a.ObjectTermID, a.ValueText, a.KnowledgeID, a.ChunkID, a.EvidenceQuote, a.ValueNumber, a.Unit})
		sum := sha256.Sum256(hashInput)
		a.AssertionHash = hex.EncodeToString(sum[:])
		assertions = append(assertions, a)
		switch a.Status {
		case types.StructuredStatusPublished:
			published++
		case types.StructuredStatusPending:
			pending++
		default:
			rejected++
		}
	}
	if published == 0 {
		task.Status = "failed"
		task.ErrorMessage = "no assertion passed evidence and identity validation"
		task.Stats = types.JSONMap{"published": 0, "pending": pending, "rejected": rejected}
		_ = s.structuredRepo.SaveTask(ctx, task)
		return nil, errors.New(task.ErrorMessage)
	}
	task.Status = types.StructuredStatusPublished
	task.Stats = types.JSONMap{"published": published, "pending": pending, "rejected": rejected, "candidates": len(out.Assertions)}
	stats["published"], stats["pending"], stats["rejected"] = published, pending, rejected
	return &interfaces.StructuredDocumentReplacement{Task: task, Terms: orderedTerms, Assertions: assertions}, nil
}

func (s *wikiIngestService) mapStructuredDocument(
	ctx context.Context, chatModel chat.Chat, payload WikiIngestPayload, op WikiPendingOp,
	chunks []*types.Chunk, docTitle string, batchCtx *WikiBatchContext, wikiSpan *Span,
) (*docIngestResult, []SlugUpdate, error) {
	if s.structuredRepo == nil {
		return nil, nil, errors.New("structured knowledge repository is unavailable")
	}
	sourceHash := structuredSourceHash(chunks)
	contentHash := structuredNormalizedContentHash(chunks)
	versionChecks := s.structuredDocumentVersionChecks(ctx, payload.TenantID, payload.KnowledgeBaseID, op.KnowledgeID, chunks)
	cached, err := s.structuredRepo.FindSuccessfulExtraction(ctx, payload.KnowledgeBaseID, op.KnowledgeID, sourceHash)
	if err != nil {
		return nil, nil, err
	}
	taskStats := types.JSONMap{}
	var auditTask *types.StructuredGenerationTask
	if cached == nil {
		task := &types.StructuredGenerationTask{
			ID: uuid.NewString(), TenantID: payload.TenantID, KnowledgeBaseID: payload.KnowledgeBaseID,
			KnowledgeID: op.KnowledgeID, Stage: "extract", Status: "running", Attempt: op.Attempt,
			SourceHash: sourceHash, ContentHash: contentHash, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		auditTask = task
		var replacement *interfaces.StructuredDocumentReplacement
		replacement, err = s.extractStructuredDocument(ctx, chatModel, payload, op, chunks, docTitle, batchCtx, task, wikiSpan)
		if err == nil {
			if replacement.Task.Trace == nil {
				replacement.Task.Trace = types.JSONMap{}
			}
			replacement.Task.Trace["document_version_checks"] = versionChecks
			err = s.structuredRepo.ReplaceDocument(ctx, replacement)
			if err != nil {
				// ReplaceDocument is transactional. Preserve the successful model
				// output and make the rolled-back publication visible as failed.
				task.Status = "failed"
				task.ErrorMessage = err.Error()
				task.UpdatedAt = time.Now()
				if saveErr := s.structuredRepo.SaveTask(ctx, task); saveErr != nil {
					logger.Warnf(ctx, "structured wiki: save publication failure for %s: %v", op.KnowledgeID, saveErr)
				}
			}
			taskStats = replacement.Task.Stats
		}
		if err != nil {
			s.tracker().FailSpan(ctx, wikiSpan, "STRUCTURED_EXTRACTION_FAILED", err.Error(), err)
			return nil, nil, err
		}
	} else {
		auditTask = cached
		taskStats = cached.Stats
		if taskStats == nil {
			taskStats = types.JSONMap{}
		}
		taskStats["cache_hit"] = true
	}

	// Deterministic rendering is serialized per KB. A slow document therefore
	// cannot overwrite a newer fact set with its earlier database snapshot.
	var pages []wikiIngestPageRef
	acquired, lockErr := s.withSlugLock(ctx, payload.KnowledgeBaseID, "structured-publish", func() error {
		var publishErr error
		pages, publishErr = s.publishStructuredKnowledgeBase(ctx, payload.TenantID, payload.KnowledgeBaseID)
		return publishErr
	})
	if lockErr != nil {
		return nil, nil, lockErr
	}
	if !acquired {
		return nil, nil, errors.New("structured wiki publish lock is busy")
	}
	if auditTask != nil {
		if auditTask.Trace == nil {
			auditTask.Trace = types.JSONMap{}
		}
		auditTask.Trace["document_version_checks"] = versionChecks
		pageTrace := make([]types.JSONMap, 0, len(pages))
		for _, page := range pages {
			pageTrace = append(pageTrace, types.JSONMap{"slug": page.Slug, "title": page.Title})
		}
		auditTask.Trace["final_pages"] = pageTrace
		if saveErr := s.structuredRepo.SaveTask(ctx, auditTask); saveErr != nil {
			logger.Warnf(ctx, "structured wiki: save final trace for %s: %v", op.KnowledgeID, saveErr)
		}
	}
	return &docIngestResult{
		KnowledgeID: op.KnowledgeID, DocTitle: docTitle, Summary: "已发布可追溯结构化事实",
		Pages: pages, WikiSpan: wikiSpan, MapStats: taskStats,
	}, nil, nil
}

func (s *wikiIngestService) retractStructuredDocument(
	ctx context.Context, tenantID uint64, kbID, knowledgeID string,
) error {
	if s.structuredRepo == nil {
		return errors.New("structured knowledge repository is unavailable")
	}
	if err := s.structuredRepo.RetractDocument(ctx, tenantID, kbID, knowledgeID); err != nil {
		return err
	}
	acquired, err := s.withSlugLock(ctx, kbID, "structured-publish", func() error {
		_, publishErr := s.publishStructuredKnowledgeBase(ctx, tenantID, kbID)
		return publishErr
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("structured wiki publish lock is busy")
	}
	return nil
}

func structuredPageMetadata() types.JSON {
	raw, _ := json.Marshal(map[string]any{"generation_mode": "structured", "managed": true, "render_version": "natural-v1"})
	return types.JSON(raw)
}

func structuredPageHasNaturalRendering(page *types.WikiPage) bool {
	if page == nil {
		return false
	}
	meta, err := page.PageMetadata.Map()
	return err == nil && meta["render_version"] == "natural-v1"
}

func structuredPageIsManaged(page *types.WikiPage) bool {
	if page == nil {
		return false
	}
	meta, err := page.PageMetadata.Map()
	return err == nil && meta["generation_mode"] == "structured" && meta["managed"] == true
}

func structuredPageIsHumanEdited(page *types.WikiPage) bool {
	return page != nil && (page.LastEditSource == types.WikiEditSourceUser || page.LastEditSource == types.WikiEditSourceAgent)
}

func structuredAssertionValue(a *types.StructuredAssertion, terms map[string]*types.StructuredTerm) string {
	parts := make([]string, 0, 3)
	if object := terms[a.ObjectTermID]; object != nil {
		parts = append(parts, fmt.Sprintf("[[term/%s|%s]]", object.ID, object.CanonicalName))
	}
	if a.ValueText != "" {
		parts = append(parts, a.ValueText)
	}
	if a.ValueNumber != nil {
		value := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", *a.ValueNumber), "0"), ".")
		if a.Unit != "" {
			value += " " + a.Unit
		}
		parts = append(parts, value)
	} else if a.Unit != "" {
		parts = append(parts, a.Unit)
	}
	return strings.Join(parts, "；")
}

func renderStructuredAssertion(a *types.StructuredAssertion, terms map[string]*types.StructuredTerm) string {
	value := structuredAssertionValue(a, terms)
	qualifiers := ""
	if len(a.Qualifiers) > 0 {
		raw, _ := json.Marshal(a.Qualifiers)
		qualifiers = fmt.Sprintf("\n  - 适用条件：`%s`", raw)
	}
	return fmt.Sprintf("- **%s**：%s%s\n  - 证据：文档 `%s`，分块 `%s`\n  - 原文：%s",
		a.Predicate, value, qualifiers, a.KnowledgeID, a.ChunkID, a.EvidenceQuote)
}

func renderStructuredTermPage(
	term *types.StructuredTerm, terms map[string]*types.StructuredTerm,
	outgoing, incoming []*types.StructuredAssertion,
) (content, summary string, sources, chunks []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n类型：`%s`。本页仅由带原文证据的结构化事实渲染。\n", term.CanonicalName, term.TermType)
	if len(term.Aliases) > 0 {
		fmt.Fprintf(&b, "\n别名：%s\n", strings.Join(term.Aliases, "、"))
	}
	if len(outgoing) > 0 {
		b.WriteString("\n## 事实与参数\n\n")
		for _, a := range outgoing {
			b.WriteString(renderStructuredAssertion(a, terms) + "\n")
			sources = append(sources, a.KnowledgeID)
			chunks = append(chunks, a.ChunkID)
		}
	}
	if len(incoming) > 0 {
		b.WriteString("\n## 被关联事实\n\n")
		for _, a := range incoming {
			subject := terms[a.SubjectTermID]
			if subject == nil {
				continue
			}
			fmt.Fprintf(&b, "- 来源术语：[[term/%s|%s]]\n%s\n", subject.ID, subject.CanonicalName, renderStructuredAssertion(a, terms))
			sources = append(sources, a.KnowledgeID)
			chunks = append(chunks, a.ChunkID)
		}
	}
	first := ""
	if len(outgoing) > 0 {
		first = strings.TrimSpace(outgoing[0].ValueText)
		if first == "" {
			first = structuredAssertionValue(outgoing[0], terms)
		}
	}
	summary = fmt.Sprintf("%s：%d 条直接事实，%d 条关联事实。", term.CanonicalName, len(outgoing), len(incoming))
	if first != "" {
		summary = previewText(term.CanonicalName+"："+first, 180)
	}
	return b.String(), summary, dedupStrings(sources), dedupStrings(chunks)
}

func structuredCategoryPath(term *types.StructuredTerm, taxonomy *types.StructuredTaxonomyVersion) []string {
	path := []string{"概念"}
	if taxonomy != nil {
		if raw, ok := taxonomy.Rules[term.TermType]; ok {
			switch values := raw.(type) {
			case []string:
				path = append([]string(nil), values...)
			case []any:
				path = nil
				for _, value := range values {
					if text, ok := value.(string); ok {
						path = append(path, text)
					}
				}
			}
		}
	}
	name := types.NormalizeStructuredTermName(term.CanonicalName)
	if term.TermType == "machine" && strings.Contains(name, "加弹机") {
		path = []string{"设备", "加弹机"}
	}
	if term.TermType == "component" && strings.Contains(name, "摩擦盘") {
		path = []string{"设备", "部件", "摩擦盘"}
	}
	return types.CleanWikiCategoryPath(path)
}

func (s *wikiIngestService) upsertStructuredPage(
	ctx context.Context, tenantID uint64, kbID string, page *types.WikiPage, taxonomy *types.StructuredTaxonomyVersion,
	term *types.StructuredTerm, existing map[string]*types.WikiPage,
) error {
	return s.upsertStructuredPageAtPath(ctx, tenantID, kbID, page, taxonomy, term, existing, nil)
}

func (s *wikiIngestService) upsertStructuredPageAtPath(
	ctx context.Context, tenantID uint64, kbID string, page *types.WikiPage, taxonomy *types.StructuredTaxonomyVersion,
	term *types.StructuredTerm, existing map[string]*types.WikiPage, pathOverride []string,
) error {
	return s.upsertStructuredPageAtPathWithLegacyAdoption(ctx, tenantID, kbID, page, taxonomy, term, existing, pathOverride, false)
}

// upsertStructuredPageAtPathWithLegacyAdoption keeps the default protection for
// human and unmanaged pages. Legacy adoption is enabled only by the canonical
// page publisher after it has found one unambiguous old entity/concept page.
func (s *wikiIngestService) upsertStructuredPageAtPathWithLegacyAdoption(
	ctx context.Context, tenantID uint64, kbID string, page *types.WikiPage, taxonomy *types.StructuredTaxonomyVersion,
	term *types.StructuredTerm, existing map[string]*types.WikiPage, pathOverride []string, adoptLegacy bool,
) error {
	old := existing[page.Slug]
	if old != nil && (structuredPageIsHumanEdited(old) || (!structuredPageIsManaged(old) && !adoptLegacy)) {
		logger.Warnf(ctx, "structured wiki: preserve human/unmanaged page %s", page.Slug)
		return nil
	}
	path := pathOverride
	if path == nil && term != nil {
		path = structuredCategoryPath(term, taxonomy)
	}
	folderID, cleanPath, _, err := s.wikiService.FindOrCreateFolderPath(ctx, kbID, tenantID, path)
	if err != nil {
		return err
	}
	page.FolderID = folderID
	page.CategoryPath = cleanPath
	page.PageMetadata = structuredPageMetadata()
	page.Status = types.WikiPageStatusPublished
	ctx = types.WithWikiEditSource(ctx, types.WikiEditSourcePipeline)
	if old != nil {
		page.ID = old.ID
		page.Version = old.Version
		page.CreatedAt = old.CreatedAt
		_, err = s.wikiService.UpdatePage(types.WithWikiShrinkAllowed(ctx), page)
		return err
	}
	page.ID = uuid.NewString()
	page.Version = 1
	_, err = s.wikiService.CreatePage(ctx, page)
	return err
}

func (s *wikiIngestService) publishStructuredKnowledgeBaseBeforeLayering(
	ctx context.Context, tenantID uint64, kbID string,
) ([]wikiIngestPageRef, error) {
	taxonomy, err := s.structuredRepo.EnsureTaxonomy(ctx, tenantID, kbID)
	if err != nil {
		return nil, err
	}
	terms, assertions, err := s.structuredRepo.LoadKnowledgeBase(ctx, kbID)
	if err != nil {
		return nil, err
	}
	termByID := make(map[string]*types.StructuredTerm, len(terms))
	for _, term := range terms {
		termByID[term.ID] = term
	}
	outgoing := make(map[string][]*types.StructuredAssertion)
	incoming := make(map[string][]*types.StructuredAssertion)
	documentFacts := make(map[string]int)
	for _, a := range assertions {
		outgoing[a.SubjectTermID] = append(outgoing[a.SubjectTermID], a)
		if a.ObjectTermID != "" {
			incoming[a.ObjectTermID] = append(incoming[a.ObjectTermID], a)
		}
		documentFacts[a.KnowledgeID]++
	}
	pages, err := s.wikiService.ListAllPages(ctx, kbID)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]*types.WikiPage, len(pages))
	for _, page := range pages {
		existing[page.Slug] = page
	}
	desired := make(map[string]struct{})
	refs := make([]wikiIngestPageRef, 0)
	for _, term := range terms {
		if term.Status != types.StructuredStatusPublished || (len(outgoing[term.ID]) == 0 && len(incoming[term.ID]) == 0) {
			continue
		}
		content, summary, sources, chunks := renderStructuredTermPage(term, termByID, outgoing[term.ID], incoming[term.ID])
		if strings.TrimSpace(content) == "" || len(sources) == 0 {
			continue
		}
		slug := "term/" + term.ID
		parentSlug := ""
		if parent := termByID[term.ParentID]; parent != nil && parent.Status == types.StructuredStatusPublished {
			parentSlug = "term/" + parent.ID
		}
		page := &types.WikiPage{
			TenantID: tenantID, KnowledgeBaseID: kbID, Slug: slug, Title: term.CanonicalName,
			PageType: types.WikiPageTypeConcept, Content: content, Summary: summary, Aliases: term.Aliases,
			ParentSlug: parentSlug, SourceRefs: sources, ChunkRefs: chunks,
		}
		if term.TermType == "machine" || term.TermType == "component" || term.TermType == "material" ||
			term.TermType == "fiber" || term.TermType == "organization" {
			page.PageType = types.WikiPageTypeEntity
		}
		if err := s.upsertStructuredPage(ctx, tenantID, kbID, page, taxonomy, term, existing); err != nil {
			return nil, fmt.Errorf("publish structured term %s: %w", term.CanonicalName, err)
		}
		desired[slug] = struct{}{}
		refs = append(refs, wikiIngestPageRef{Slug: slug, Title: term.CanonicalName})
	}

	for knowledgeID, count := range documentFacts {
		title := knowledgeID
		if knowledge, getErr := s.knowledgeSvc.GetKnowledgeByIDOnly(ctx, knowledgeID); getErr == nil && knowledge != nil && knowledge.Title != "" {
			title = knowledge.Title
		}
		slug := "summary/" + knowledgeID
		content := fmt.Sprintf("# %s\n\n本资料已发布 %d 条通过原文证据校验的事实。正文摘要由独立摘要任务维护；本页不以抽取结果代替摘要。\n", title, count)
		page := &types.WikiPage{
			TenantID: tenantID, KnowledgeBaseID: kbID, Slug: slug, Title: title,
			PageType: types.WikiPageTypeSummary, Content: content,
			Summary: fmt.Sprintf("已发布 %d 条可追溯事实。", count), SourceRefs: []string{knowledgeID},
		}
		if err := s.upsertStructuredPage(ctx, tenantID, kbID, page, taxonomy, nil, existing); err != nil {
			return nil, err
		}
		desired[slug] = struct{}{}
		refs = append(refs, wikiIngestPageRef{Slug: slug, Title: title})
	}

	pruneFolders := make([]string, 0)
	for slug, page := range existing {
		if !structuredPageIsManaged(page) || structuredPageIsHumanEdited(page) {
			continue
		}
		if _, ok := desired[slug]; ok || slug == "index" {
			continue
		}
		if page.FolderID != "" {
			pruneFolders = append(pruneFolders, page.FolderID)
		}
		if err := s.wikiService.DeletePage(ctx, kbID, slug); err != nil {
			return nil, fmt.Errorf("archive stale structured page %s: %w", slug, err)
		}
	}
	if len(pruneFolders) > 0 {
		_, _ = s.wikiService.PruneEmptyFolderChains(ctx, kbID, pruneFolders)
	}
	index, err := s.wikiService.GetIndex(ctx, kbID)
	if err == nil && !structuredPageIsHumanEdited(index) {
		index.Content = fmt.Sprintf("# Wiki Index\n\n本 Wiki 由 %d 条证据事实确定性渲染；目录来自版本化分类配置 v%d，不由模型逐页编写。\n", len(assertions), taxonomy.Version)
		index.Summary = "证据约束的结构化知识视图"
		index.PageMetadata = structuredPageMetadata()
		_, _ = s.wikiService.UpdatePage(types.WithWikiEditSource(ctx, types.WikiEditSourcePipeline), index)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Slug < refs[j].Slug })
	return refs, nil
}
