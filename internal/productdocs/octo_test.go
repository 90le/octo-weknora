package productdocs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOctoGuidesStaySeparateFromUpstreamAndOperations(t *testing.T) {
	lib, err := Default()
	require.NoError(t, err)
	require.Len(t, lib.Docs("product"), 4)
	for _, name := range []string{"configuration", "knowledge-ops", "datasources", "im-sandbox"} {
		doc, _, ok := lib.Doc("product/" + name)
		require.True(t, ok)
		require.Equal(t, octoDocsRoot+"product/"+name+".md", doc.URL())
		linked, _, ok := lib.Doc(doc.URL())
		require.True(t, ok)
		require.Same(t, doc, linked)
	}
	for _, ref := range []string{"ops/runbook", "../ops/releases.md", "ops/acceptance"} {
		_, _, ok := lib.Doc(ref)
		require.False(t, ok)
	}
	require.NotEmpty(t, lib.Search("运营报告", "product", 5))
	require.Equal(t, octoDocsRoot+"product/knowledge-ops.md", resolveLink("product/configuration", "knowledge-ops.md"))
}
