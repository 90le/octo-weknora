package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type versionInfoReader struct {
	interfaces.DocumentReader
	version  string
	commitID string
	err      error
}

func (r versionInfoReader) GetVersionInfo(context.Context) (string, string, error) {
	return r.version, r.commitID, r.err
}

func TestSystemInfoDocReaderVersionIsOptional(t *testing.T) {
	for _, tt := range []struct {
		name   string
		reader versionInfoReader
		want   bool
	}{
		{name: "connected", reader: versionInfoReader{version: "0.8.3", commitID: "abcdef0"}, want: true},
		{name: "unavailable", reader: versionInfoReader{err: errors.New("docreader unavailable")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := &SystemHandler{documentReader: tt.reader}
			r := gin.New()
			r.GET("/api/v1/system/info", h.GetSystemInfo)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil))
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			if tt.want {
				assert.Contains(t, w.Body.String(), `"docreader_version":"0.8.3"`)
				assert.Contains(t, w.Body.String(), `"docreader_commit_id":"abcdef0"`)
			} else {
				assert.NotContains(t, w.Body.String(), `"docreader_version"`)
				assert.NotContains(t, w.Body.String(), `"docreader_commit_id"`)
			}
		})
	}
}
