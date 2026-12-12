package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadArtifactPagesLongLinesWithoutSandboxOrContentLoss(t *testing.T) {
	ref := "resource://" + strings.Repeat("a", 22)
	body := strings.Repeat("章节正文", 4000)
	source := &memoryWebPages{pages: map[string]string{ref: body}}
	reader := NewReadFileTool(nil).WithArtifacts(source)
	input := ReadFileInput{Path: ref, MaxBytes: 2048}
	var previous int
	var collected strings.Builder
	for attempts := 0; ; attempts++ {
		require.Less(t, attempts, 100)
		args, err := json.Marshal(input)
		require.NoError(t, err)
		result, err := reader.Execute(t.Context(), args)
		require.NoError(t, err)
		require.True(t, result.Success, result.Error)
		_, text, ok := strings.Cut(result.Output, "\n```\n")
		require.True(t, ok)
		text, _, ok = strings.Cut(text, "\n```\n")
		require.True(t, ok)
		collected.WriteString(text)
		if result.Data["truncated"] == false {
			break
		}
		input.Offset = result.Data["next_offset"].(int)
		input.LineOffset = result.Data["next_line_offset"].(int)
		require.Greater(t, input.LineOffset, previous)
		previous = input.LineOffset
	}
	require.Positive(t, previous)
	require.Equal(t, body, collected.String())
	input.LineOffset, input.Offset, input.Query = 0, 0, "章节"
	args, err := json.Marshal(input)
	require.NoError(t, err)
	found, err := reader.Execute(t.Context(), args)
	require.NoError(t, err)
	require.True(t, found.Success, found.Error)
	missing, err := NewReadFileTool(nil).Execute(t.Context(), args)
	require.NoError(t, err)
	require.False(t, missing.Success)
	require.Contains(t, missing.Error, "generated file access")
}

type missingScopedArtifact struct{ err error }

func (s missingScopedArtifact) Read(context.Context, string) ([]byte, error) { return nil, s.err }

func TestSharedResourceReferenceHonorsBothReaders(t *testing.T) {
	attempts := 0
	source := &fakeKBResourceReader{fn: func(context.Context, string, bool) (*KnowledgeResourceReadResult, error) {
		attempts++
		return nil, errors.New("outside knowledge scope")
	}}
	reader := NewReadFileTool(nil).WithKnowledgeResources(source)
	args, err := json.Marshal(ReadFileInput{Path: "resource://" + strings.Repeat("a", 22)})
	require.NoError(t, err)
	reader.WithArtifacts(missingScopedArtifact{errors.New("permission denied")})
	denied, err := reader.Execute(t.Context(), args)
	require.NoError(t, err)
	require.False(t, denied.Success)
	require.Zero(t, attempts)
	reader.WithArtifacts(missingScopedArtifact{ErrArtifactNotFound})
	missing, err := reader.Execute(t.Context(), args)
	require.NoError(t, err)
	require.False(t, missing.Success)
	require.Equal(t, 1, attempts)
}
