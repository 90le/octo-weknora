package service

import (
	"context"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/answerevidence"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

type dataURIImageDescriber interface {
	DescribeDataURIImages(context.Context, []string) []string
}

func agentImageDescriber(engine any) func(context.Context, []string) []string {
	describer, ok := engine.(dataURIImageDescriber)
	if !ok || describer == nil {
		return nil
	}
	return func(ctx context.Context, urls []string) []string {
		imageCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		return describer.DescribeDataURIImages(imageCtx, urls)
	}
}

// composeAgentImageQuery keeps images on the query when the chat model can
// see them. Otherwise it uses an existing description, or asks the VLM
// describer, so a text-only agent still receives the upload.
func composeAgentImageQuery(
	ctx context.Context,
	query, description string,
	vision bool,
	urls []string,
	describe func(context.Context, []string) []string,
) (string, []string) {
	if vision && len(urls) > 0 {
		return query, urls
	}
	text := strings.TrimSpace(description)
	if text == "" && len(urls) > 0 && describe != nil {
		var kept []string
		for _, part := range describe(ctx, urls) {
			if part = strings.TrimSpace(part); part != "" {
				kept = append(kept, part)
			}
		}
		text = strings.Join(kept, "\n")
	}
	if text != "" {
		return query + "\n\n[用户上传图片内容]\n" + text, nil
	}
	return query, nil
}

// buildAgentModelInput fixes the evidence policy from the original user turn.
// Neither generated image descriptions nor attachments can broaden it.
func buildAgentModelInput(
	ctx context.Context, req *types.QARequest, supportsVision bool,
	describe func(context.Context, []string) []string,
) (context.Context, string, []string) {
	// Preserve any classification by Octo ingress after mention normalization.
	ctx = answerevidence.WithContract(ctx, req.Query)
	agentQuery, agentImageURLs := composeAgentImageQuery(
		ctx, req.Query, req.ImageDescription, supportsVision, req.ImageURLs, describe,
	)
	if len(req.ImageURLs) > 0 && len(agentImageURLs) == 0 && agentQuery == req.Query {
		logger.Warnf(ctx, "Agent model cannot view %d image(s) and no description was produced", len(req.ImageURLs))
	}
	if req.QuotedContext != "" {
		agentQuery += "\n\n" + req.QuotedContext
	}
	if len(req.Attachments) > 0 {
		agentQuery += req.Attachments.BuildAgentPrompt()
	}
	return ctx, agentQuery, agentImageURLs
}
