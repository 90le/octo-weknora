package im

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type failingQuoteDownloader struct{ *lifecycleTestAdapter }

func (failingQuoteDownloader) DownloadFile(context.Context, *IncomingMessage) (io.ReadCloser, string, error) {
	return nil, "", errors.New("untrusted Octo attachment URL")
}

func quotedFileMessage() *IncomingMessage {
	return &IncomingMessage{
		Platform: "octo", MessageType: MessageTypeText, Content: "test",
		Quote: &QuotedMessage{
			MessageID: "1", NonTextType: "file",
			FileKey: "https://cdn.deepminer.com.cn/a.md", FileName: "CRM.md", FileSize: 10,
		},
	}
}

func TestPrepareIMAttachmentsReadsQuotedFile(t *testing.T) {
	adapter := &attachmentTestAdapter{
		lifecycleTestAdapter: &lifecycleTestAdapter{}, content: []byte("# CRM\nbody"), fileName: "CRM.md",
	}
	msg := quotedFileMessage()
	original := msg.Quote
	attachments, images, downloaded, err := (&Service{}).prepareIMAttachments(context.Background(), msg, adapter)
	if err != nil || len(attachments) != 1 || len(images) != 0 {
		t.Fatalf("quoted file: attachments=%d images=%d err=%v", len(attachments), len(images), err)
	}
	if downloaded != nil {
		t.Fatal("a quoted file must never be saved to a knowledge base")
	}
	if !strings.Contains(attachments[0].Content, "body") {
		t.Fatalf("quoted file content not exposed: %+v", attachments[0])
	}
	if !msg.Quote.AttachmentReady || original.AttachmentReady {
		t.Fatal("quote state must be set on a copy, not on the shared value")
	}
	got := formatQuotedContext(msg.Quote)
	if !strings.Contains(got, "CRM.md") || !strings.Contains(got, "已作为本轮附件提供") {
		t.Fatalf("quote instruction = %q", got)
	}
}

func TestPrepareIMAttachmentsQuotedFileFailureDoesNotAbortTurn(t *testing.T) {
	msg := quotedFileMessage()
	attachments, _, _, err := (&Service{}).prepareIMAttachments(
		context.Background(), msg, failingQuoteDownloader{&lifecycleTestAdapter{}})
	if err != nil || len(attachments) != 0 {
		t.Fatalf("a quoted attachment failure must not fail the question: %d %v", len(attachments), err)
	}
	got := formatQuotedContext(msg.Quote)
	if msg.Quote.AttachmentError == "" || !strings.Contains(got, "读取失败") ||
		!strings.Contains(got, "不要猜测") || strings.Contains(got, "untrusted") {
		t.Fatalf("failure must be honest and not leak internals: %q", got)
	}
}

func TestPrepareIMAttachmentsQuotedFileOverLimit(t *testing.T) {
	msg := quotedFileMessage()
	msg.Quote.FileSize = int64(maxIMAttachmentBytes) + 1
	adapter := &attachmentTestAdapter{
		lifecycleTestAdapter: &lifecycleTestAdapter{}, content: []byte("x"), fileName: "a.md",
	}
	attachments, _, _, err := (&Service{}).prepareIMAttachments(context.Background(), msg, adapter)
	if err != nil || len(attachments) != 0 || msg.Quote.AttachmentError == "" {
		t.Fatalf("oversize quote: %d %v %q", len(attachments), err, msg.Quote.AttachmentError)
	}
}

func TestPrepareIMAttachmentsQuotedImageUsesVision(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	adapter := &attachmentTestAdapter{lifecycleTestAdapter: &lifecycleTestAdapter{}, content: jpeg, fileName: "p.jpg"}
	msg := quotedFileMessage()
	msg.Quote.NonTextType, msg.Quote.FileName = "image", "p.jpg"
	attachments, images, _, err := (&Service{}).prepareIMAttachments(context.Background(), msg, adapter)
	if err != nil || len(attachments) != 1 || len(images) != 1 {
		t.Fatalf("quoted image: %d %d %v", len(attachments), len(images), err)
	}
}

func TestQuotedFileWithoutURLKeepsHonestFallback(t *testing.T) {
	msg := &IncomingMessage{Quote: &QuotedMessage{NonTextType: "file"}}
	attachments, _, _, err := (&Service{}).prepareIMAttachments(
		context.Background(), msg, &attachmentTestAdapter{lifecycleTestAdapter: &lifecycleTestAdapter{}})
	if err != nil || len(attachments) != 0 {
		t.Fatalf("%d %v", len(attachments), err)
	}
	if !strings.Contains(formatQuotedContext(msg.Quote), "无法查看") {
		t.Fatal("a quote without a URL must keep the unreadable fallback")
	}
}

func TestMentionOnlyQuotingFileGetsQuestion(t *testing.T) {
	msg := quotedFileMessage()
	msg.Extra = map[string]string{"octo_addressed": "true", OctoQuestionTextKey: ""}
	if got := imQuestionText(msg); !strings.Contains(got, "CRM.md") {
		t.Fatalf("question = %q", got)
	}
	if _, empty := emptyIncomingMessageReply(msg); empty {
		t.Fatal("quote-only file question was rejected as empty")
	}
}

func TestPrepareIMAttachmentsQuotedUnsupportedBinaryReportsError(t *testing.T) {
	adapter := &attachmentTestAdapter{
		lifecycleTestAdapter: &lifecycleTestAdapter{}, content: []byte("PK\x03\x04"), fileName: "archive.zip",
	}
	msg := quotedFileMessage()
	msg.Quote.FileName = "archive.zip"
	attachments, _, _, err := (&Service{}).prepareIMAttachments(context.Background(), msg, adapter)
	if err != nil || len(attachments) != 0 || msg.Quote.AttachmentReady || msg.Quote.AttachmentError == "" {
		t.Fatalf("unextracted binary should report failure: %d %v %+v", len(attachments), err, msg.Quote)
	}
	if got := formatQuotedContext(msg.Quote); !strings.Contains(got, "读取失败") {
		t.Fatalf("expected honest failure prompt, got %q", got)
	}
}

func TestFormatQuotedContextKeepsTextAndAttachmentNote(t *testing.T) {
	got := formatQuotedContext(&QuotedMessage{
		Content:         "看图[图片]",
		NonTextType:     "image",
		FileKey:         "https://cdn.deepminer.com.cn/files/c.png",
		FileName:        "image.png",
		AttachmentReady: true,
	})
	if !strings.Contains(got, "<quoted_message>\n看图[图片]\n</quoted_message>") ||
		!strings.Contains(got, "image.png") || !strings.Contains(got, "已作为本轮附件提供") {
		t.Fatalf("expected both text and attachment note, got %q", got)
	}
}
