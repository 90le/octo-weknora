package vlm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/utils/ollama"
)

// A reply the model stopped because it ran out of tokens or context is
// incomplete: it must surface as ErrTruncatedCompletion, like the remote VLM.
func TestOllamaPredictRejectsTruncatedReply(t *testing.T) {
	for _, tc := range []struct {
		name       string
		doneReason string
		wantErr    bool
	}{
		{"length", "length", true},
		{"stop", "stop", false},
		{"absent", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodHead {
					w.WriteHeader(http.StatusOK)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				body := map[string]any{
					"message": map[string]any{"role": "assistant", "content": "cut-off caption"},
					"done":    true,
				}
				if tc.doneReason != "" {
					body["done_reason"] = tc.doneReason
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer server.Close()
			t.Setenv("OLLAMA_BASE_URL", server.URL)
			service, err := ollama.GetOllamaService()
			if err != nil {
				t.Fatalf("GetOllamaService() error = %v", err)
			}
			model, err := NewOllamaVLM(&Config{ModelName: "test"}, service)
			if err != nil {
				t.Fatalf("NewOllamaVLM() error = %v", err)
			}

			result, err := model.Predict(context.Background(), nil, "describe")
			if tc.wantErr {
				if !errors.Is(err, ErrTruncatedCompletion) {
					t.Fatalf("Predict() error = %v, want ErrTruncatedCompletion", err)
				}
				if result != "" {
					t.Fatalf("Predict() result = %q, want empty", result)
				}
				return
			}
			if err != nil {
				t.Fatalf("Predict() error = %v", err)
			}
			if result != "cut-off caption" {
				t.Fatalf("Predict() result = %q", result)
			}
		})
	}
}
