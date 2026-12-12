package session

import (
	"strings"
	"testing"
)

func TestImageAnalysisPromptUsesRequestLanguage(t *testing.T) {
	for _, question := range []string{"", "Which section contains the total?"} {
		got := buildImageAnalysisPrompt(question, "Japanese")
		if !strings.Contains(got, "in Japanese") || !strings.Contains(got, question) {
			t.Fatalf("image prompt omitted language or question: %q", got)
		}
	}
}
