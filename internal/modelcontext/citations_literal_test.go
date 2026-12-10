package modelcontext

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A <ref> tag whose id is not shaped like a source handle is prose: repeating
// a citation example in an answer must not delete it. Handles are short keys
// such as c1, so an id of that shape still fails closed when unregistered.
func TestLiteralRefTextSurvivesCitationExpansion(t *testing.T) {
	cases := []struct {
		name     string
		register bool
		in       string
		want     string
	}{
		{
			name: "unregistered handle-shaped id still disappears",
			in:   `引用标签的写法是 <ref id="c1"/>。`,
			want: `引用标签的写法是 。`,
		},
		{
			name:     "registered handle still expands",
			register: true,
			in:       `引用标签的写法是 <ref id="c1"/>。`,
			want:     `引用标签的写法是 <kb doc="Doc" chunk_id="chunk-1" />。`,
		},
		{
			name: "id that is not handle-shaped stays",
			in:   `引用标签的写法是 <ref id="example"/>。`,
			want: `引用标签的写法是 <ref id="example"/>。`,
		},
		{
			name: "other attribute names stay",
			in:   `引用标签的写法是 <ref weknora_id="c1"/>。`,
			want: `引用标签的写法是 <ref weknora_id="c1"/>。`,
		},
		{
			name: "bare tag text stays",
			in:   `引用标签的写法是 <ref arbitrary text>。`,
			want: `引用标签的写法是 <ref arbitrary text>。`,
		},
		{
			name:     "unregistered non-handle id stays even with citations on",
			register: true,
			in:       "写法是 `<ref id=\"example\"/>`。",
			want:     "写法是 `<ref id=\"example\"/>`。",
		},
		{
			name:     "single-quoted prose stays",
			register: true,
			in:       `例 <ref id='example'/> 完`,
			want:     `例 <ref id='example'/> 完`,
		},
		{
			// refTagRE only matches a double-quoted id, so a single-quoted handle
			// was never expandable here. It is a source-shaped attempt though, so
			// it keeps failing closed instead of turning into prose.
			name:     "single-quoted handle still disappears",
			register: true,
			in:       `见 <ref id='c1'/>`,
			want:     `见 `,
		},
		{
			name: "fabricated handle still disappears",
			in:   `伪造 <ref id="c999"/>。`,
			want: `伪造 。`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry := newSourceRegistry()
			if tc.register {
				registry.RegisterChunk(ChunkReference{ChunkID: "chunk-1", DocumentTitle: "Doc"})
			}
			require.Equal(t, tc.want, registry.ExpandText(tc.in))

			var streamed strings.Builder
			decoder := newCitationStreamExpander(registry)
			for i := range len(tc.in) {
				streamed.WriteString(decoder.Feed(tc.in[i : i+1]))
			}
			streamed.WriteString(decoder.Flush())
			require.Equal(t, tc.want, streamed.String(), "streamed output")
		})
	}
}

// The same guarantee has to hold when the tag is split across stream chunks,
// which is the case that reaches real answers.
func TestLiteralRefSplitAcrossChunks(t *testing.T) {
	registry := newSourceRegistry()
	text := `写法是 <ref weknora_id="c1"/>，以及 <ref id="example"/>。`
	for split := 0; split <= len(text); split++ {
		decoder := newCitationStreamExpander(registry)
		got := decoder.Feed(text[:split]) + decoder.Feed(text[split:]) + decoder.Flush()
		require.Equal(t, text, got, "split at %d", split)
	}
}

// With citations disabled the protocol tags are still removed; prose is not
// protocol, so it stays.
func TestDisabledCitationsKeepLiteralRefText(t *testing.T) {
	registry := newSourceRegistry(false)
	registry.RegisterChunk(ChunkReference{ChunkID: "chunk-1", DocumentTitle: "Doc"})
	require.Equal(t, `literal <ref id="example"/> done`,
		registry.ExpandText(`literal <ref id="example"/> done`))
	require.Equal(t, "protocol  done",
		registry.ExpandText(`protocol <ref id="c1"/> done`))
}
