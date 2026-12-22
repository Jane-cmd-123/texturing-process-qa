package agent

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/stretchr/testify/require"
)

func TestReplaySignatureIgnoresArgumentOrder(t *testing.T) {
	first, ok := replaySignature("search_knowledge", map[string]any{
		"query": "毛丝", "limit": float64(10),
	})
	require.True(t, ok)
	second, ok := replaySignature("search_knowledge", map[string]any{
		"limit": float64(10), "query": "毛丝",
	})
	require.True(t, ok)
	require.Equal(t, first, second)

	different, ok := replaySignature("search_knowledge", map[string]any{
		"query": "绊丝", "limit": float64(10),
	})
	require.True(t, ok)
	require.NotEqual(t, first, different)

	_, ok = replaySignature("write_sandbox_file", map[string]any{"path": "a.txt"})
	require.False(t, ok, "mutating tools must never be replayed")
}

func TestUpsertSearchGuidanceKeepsSingleMessage(t *testing.T) {
	messages := []chat.Message{
		{Role: "system", Content: "system prompt"},
		{Role: "user", Content: "question"},
		{Role: "user", Content: "The latest knowledge searches returned no new chunks for 2 consecutive searches. ..."},
		{Role: "assistant", Content: "thinking"},
		{Role: "user", Content: "The latest knowledge searches returned no new chunks for 3 consecutive searches. ..."},
	}

	got := upsertSearchGuidance(messages,
		"The same query was already executed earlier in this turn, so its earlier results were reused.")

	require.Len(t, got, 4, "the second guidance message is folded into the first")
	count := 0
	for _, msg := range got {
		if isSearchGuidance(msg) {
			count++
			require.Contains(t, msg.Content, "already executed earlier in this turn")
		}
	}
	require.Equal(t, 1, count)
}

func TestUpsertSearchGuidanceAppendsWhenAbsent(t *testing.T) {
	messages := []chat.Message{{Role: "user", Content: "question"}}

	got := upsertSearchGuidance(messages, "The latest knowledge searches returned no new chunks for 2 consecutive searches. ...")

	require.Len(t, got, 2)
	require.Equal(t, "user", got[1].Role)
	require.True(t, isSearchGuidance(got[1]))
}
