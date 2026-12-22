package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// autoVersionMetadataKey mirrors modelcontext.versionMetadataKey. It is kept
// local so the ingestion service does not depend on the modelcontext package;
// both sides must stay on the same literal ("version").
const autoVersionMetadataKey = "version"

// autoVersionSourceChars bounds what the extractor reads. A version, when it
// exists at all, is stated on the cover/title page or in the opening lines, so
// feeding the whole document only adds cost and invites the model to latch on
// to an unrelated number deep in the body.
const autoVersionSourceChars = 4000

// autoVersionPrompt is deliberately strict: it asks only for a version that is
// explicitly written down, never one inferred from dates, filenames or the
// model's own knowledge. Combined with normalizeExtractedVersion (which drops
// any token not found verbatim in the source), this keeps fabricated versions
// out of citations.
const autoVersionPrompt = `You extract a document version label from the text at the beginning of a document.

Look only at the provided text (title page, cover, header or first paragraphs). If the text EXPLICITLY states a version, output only that short version token, for example: "V1.0", "版本 2.1", "第3版", "2024版", "Revision 2.1".

Rules you must obey:
- Output ONLY the version token itself, with no explanation, quotes, prefixes or JSON.
- If no version is explicitly written in the text, output an empty string.
- Never guess or infer a version from a year, a date, a filename, a section number, or your own knowledge.
- Never output words like "none", "not specified", or a sentence.

Output: the version token or nothing.`

var autoVersionHasDigit = regexp.MustCompile(`[0-9]`)

// autoVersionBareYear rejects a bare four-digit year (e.g. "2024"): a
// publication year is not a version, and accepting it would put a meaningless
// badge on every citation of an academic paper.
var autoVersionBareYear = regexp.MustCompile(`^(19|20)[0-9]{2}$`)

// normalizeExtractedVersion validates and cleans a raw model reply. It returns
// "" (no version) unless the reply is a short, explicit token that also occurs
// verbatim in the source text — the strongest guard against a hallucinated
// version reaching a citation badge.
func normalizeExtractedVersion(raw, source string) string {
	v := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	v = strings.Trim(strings.TrimSpace(v), "\"'`“”‘’")
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "```"), "```"))
	if v == "" || strings.ContainsAny(v, "\r\n") {
		return ""
	}
	runes := []rune(v)
	if len(runes) == 0 || len(runes) > 24 {
		return ""
	}
	if !autoVersionHasDigit.MatchString(v) {
		return ""
	}
	if autoVersionBareYear.MatchString(v) {
		return ""
	}
	lower := strings.ToLower(v)
	for _, bad := range []string{"no version", "none", "not specified", "not explicitly", "没有", "未提及", "无法确定"} {
		if strings.Contains(lower, bad) {
			return ""
		}
	}
	// The token must appear in the document text, ignoring whitespace only.
	compactV := strings.ToLower(strings.Join(strings.Fields(v), ""))
	compactSrc := strings.ToLower(strings.Join(strings.Fields(source), ""))
	if compactV == "" || !strings.Contains(compactSrc, compactV) {
		return ""
	}
	return v
}

// extractDocumentVersion asks the configured LLM for an explicitly written
// version, reading only the opening of the document. It is best-effort: an
// empty result simply means "no version stated" and is not an error.
func (s *knowledgeService) extractDocumentVersion(
	ctx context.Context, chatModel chat.Chat, chunks []*types.Chunk,
) (string, error) {
	if chatModel == nil || len(chunks) == 0 {
		return "", nil
	}

	sorted := sortChunksForSummary(chunks)
	var builder strings.Builder
	for _, chunk := range sorted {
		if chunk == nil || chunk.ChunkType != types.ChunkTypeText {
			continue
		}
		builder.WriteString(chunk.Content)
		builder.WriteString("\n")
		if len([]rune(builder.String())) >= autoVersionSourceChars {
			break
		}
	}
	source := builder.String()
	runes := []rune(source)
	if len(runes) > autoVersionSourceChars {
		source = string(runes[:autoVersionSourceChars])
	}
	if strings.TrimSpace(source) == "" {
		return "", nil
	}

	thinking := false
	modelCtx := types.WithLLMCallMetadata(ctx, "document_version_extract", "")
	reply, err := chatModel.Chat(modelCtx, []chat.Message{
		{Role: "system", Content: autoVersionPrompt},
		{Role: "user", Content: source},
	}, &chat.ChatOptions{Temperature: 0, MaxTokens: 64, Thinking: &thinking})
	if err != nil {
		return "", err
	}
	if reply == nil {
		return "", nil
	}
	return normalizeExtractedVersion(reply.Content, source), nil
}

// applyExtractedVersion merges the extracted version into custom_metadata and
// persists it. It never overwrites a version the owner already recorded, and a
// blank extraction is a no-op. Returns true only when a value was written.
func (s *knowledgeService) applyExtractedVersion(
	ctx context.Context, knowledge *types.Knowledge, version string,
) (bool, error) {
	if knowledge == nil || strings.TrimSpace(version) == "" {
		return false, nil
	}
	meta, err := knowledge.CustomMetadata.Map()
	if err != nil {
		return false, err
	}
	if meta == nil {
		meta = map[string]interface{}{}
	}
	if existing, ok := meta[autoVersionMetadataKey]; ok &&
		strings.TrimSpace(fmt.Sprint(existing)) != "" {
		// Owner-authored (or previously written) version — preserve it.
		return false, nil
	}
	meta[autoVersionMetadataKey] = version
	merged, err := json.Marshal(meta)
	if err != nil {
		return false, err
	}
	if err := s.repo.UpdateKnowledgeColumn(ctx, knowledge.ID, "custom_metadata", types.JSON(merged)); err != nil {
		return false, err
	}
	knowledge.CustomMetadata = types.JSON(merged)
	return true, nil
}

// autoFillDocumentVersion is the best-effort entry point called after a
// successful summary. Any failure is logged by the caller and never fails the
// summary task or its enrichment counter.
func (s *knowledgeService) autoFillDocumentVersion(
	ctx context.Context, chatModel chat.Chat, knowledge *types.Knowledge, chunks []*types.Chunk,
) (string, error) {
	if knowledge == nil {
		return "", nil
	}
	// Respect a version already present before spending an LLM call.
	meta, err := knowledge.CustomMetadata.Map()
	if err != nil {
		return "", err
	}
	if existing, ok := meta[autoVersionMetadataKey]; ok &&
		strings.TrimSpace(fmt.Sprint(existing)) != "" {
		return "", nil
	}
	version, err := s.extractDocumentVersion(ctx, chatModel, chunks)
	if err != nil {
		return "", err
	}
	if version == "" {
		return "", nil
	}
	if _, err := s.applyExtractedVersion(ctx, knowledge, version); err != nil {
		return "", err
	}
	logger.GetLogger(ctx).Infof("auto version extracted for %s: %s", knowledge.ID, version)
	return version, nil
}
