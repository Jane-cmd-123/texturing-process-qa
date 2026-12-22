package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

func TestNormalizeExtractedVersionAcceptsExplicitTokenInSource(t *testing.T) {
	t.Parallel()
	source := "《加弹工艺研究》 版本 2.1 —— 内部技术资料"
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"plain", "版本 2.1", "版本 2.1"},
		{"with quote", `"V1.0"`, "V1.0"},
		{"with fence", "```V1.0```", "V1.0"},
		{"chinese edition", "第3版", "第3版"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := source + " " + tc.want
			if got := normalizeExtractedVersion(tc.raw, src); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeExtractedVersionRejectsFabrication(t *testing.T) {
	t.Parallel()
	source := "《加弹工艺研究》正文，未标注任何版次，2024 年发表于某期刊"
	cases := map[string]string{
		"empty":         "",
		"none":          "none",
		"no version":    "No version specified",
		"no digit":      "第二版",
		"not in source": "V9.9",
		"year only":     "2024",
		"too long":      "这是一个非常非常长的版本号说明文字根本不是版本号",
		"with newline":  "V1.0\nexplanation",
		"chinese none":  "没有明确版本号",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if got := normalizeExtractedVersion(raw, source); got != "" {
				t.Fatalf("expected rejection, got %q", got)
			}
		})
	}
}

type autoVersionRepo struct {
	interfaces.KnowledgeRepository
	updated map[string]interface{}
	err     error
}

func (r *autoVersionRepo) UpdateKnowledgeColumn(
	_ context.Context, _ string, column string, value interface{},
) error {
	if r.err != nil {
		return r.err
	}
	r.updated = map[string]interface{}{column: value}
	return nil
}

func newAutoVersionService(repo interfaces.KnowledgeRepository) *knowledgeService {
	return &knowledgeService{repo: repo}
}

func TestApplyExtractedVersionWritesOnlyWhenEmpty(t *testing.T) {
	t.Parallel()
	repo := &autoVersionRepo{}
	svc := newAutoVersionService(repo)
	k := &types.Knowledge{ID: "k1", CustomMetadata: types.JSON(`{"region":"Shanghai"}`)}

	written, err := svc.applyExtractedVersion(context.Background(), k, "版本 2.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !written {
		t.Fatal("expected version to be written")
	}
	raw, ok := repo.updated["custom_metadata"].(types.JSON)
	if !ok {
		t.Fatalf("expected custom_metadata write, got %#v", repo.updated)
	}
	var meta map[string]interface{}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("invalid merged JSON: %v", err)
	}
	if meta["version"] != "版本 2.1" {
		t.Fatalf("version not written: %#v", meta)
	}
	if meta["region"] != "Shanghai" {
		t.Fatalf("existing metadata key lost: %#v", meta)
	}
}

func TestApplyExtractedVersionDoesNotOverwriteOwnerValue(t *testing.T) {
	t.Parallel()
	repo := &autoVersionRepo{}
	svc := newAutoVersionService(repo)
	k := &types.Knowledge{ID: "k1", CustomMetadata: types.JSON(`{"version":"测试版V1"}`)}

	written, err := svc.applyExtractedVersion(context.Background(), k, "V2.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if written {
		t.Fatal("version must not be overwritten")
	}
	if repo.updated != nil {
		t.Fatalf("no write expected, got %#v", repo.updated)
	}
}

func TestApplyExtractedVersionBlankIsNoop(t *testing.T) {
	t.Parallel()
	repo := &autoVersionRepo{}
	svc := newAutoVersionService(repo)
	k := &types.Knowledge{ID: "k1", CustomMetadata: types.JSON(`{}`)}

	written, err := svc.applyExtractedVersion(context.Background(), k, "   ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if written || repo.updated != nil {
		t.Fatalf("blank extraction must be a no-op")
	}
}
