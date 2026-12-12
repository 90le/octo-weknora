package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/WeKnora/internal/types"
)

// fakeDocReader is a DocumentReader that answers PreprocessImage from a script.
// The other methods are never called by these tests, so they return zero values
// rather than pretend to implement a reader.
type fakeDocReader struct {
	rectified []byte
	fallback  bool
	err       error
	// calls records how many times PreprocessImage was asked, so a test can
	// tell "declined to straighten" from "never tried".
	calls int
	// lastImage is the bytes the service handed over, so a test can prove the
	// call used the image the caller read.
	lastImage []byte
}

func (f *fakeDocReader) Read(context.Context, *types.ReadRequest) (*types.ReadResult, error) {
	return nil, errors.New("fakeDocReader: Read is not part of these tests")
}

func (f *fakeDocReader) Reconnect(string) error { return nil }

func (f *fakeDocReader) IsConnected() bool { return true }

func (f *fakeDocReader) ListEngines(
	context.Context, map[string]string,
) ([]types.ParserEngineInfo, error) {
	return nil, nil
}

func (f *fakeDocReader) PreprocessImage(_ context.Context, image []byte) ([]byte, bool, error) {
	f.calls++
	f.lastImage = image
	return f.rectified, f.fallback, f.err
}

func TestPreprocessModeNormalization(t *testing.T) {
	cases := []struct {
		in   types.PreprocessMode
		want types.PreprocessMode
	}{
		{"", types.PreprocessOff},
		{"auto", types.PreprocessAuto},
		{"off", types.PreprocessOff},
		{"  auto  ", types.PreprocessAuto},
		// A value written by a future release, or a typo, must not turn the
		// subprocess on.
		{"force", types.PreprocessOff},
		{"AUTO", types.PreprocessOff},
	}
	for _, c := range cases {
		if got := types.NormalizePreprocessMode(c.in); got != c.want {
			t.Errorf("NormalizePreprocessMode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPreprocessModeGatesTheRound(t *testing.T) {
	base := types.ImageMultimodalPayload{EnableCaption: true, EnableOCR: true}
	attr := base
	attr.ImageAttrsEnabled = true

	cases := []struct {
		name    string
		payload types.ImageMultimodalPayload
		mode    types.PreprocessMode
		want    bool
	}{
		{"off in caption+ocr mode", base, types.PreprocessOff, false},
		{"off in attribute mode", attr, types.PreprocessOff, false},
		{"auto in caption+ocr mode", base, types.PreprocessAuto, true},
		{"auto in attribute mode", attr, types.PreprocessAuto, true},
	}
	for _, c := range cases {
		c.payload.PreprocessMode = c.mode
		plan := selectImageActionRounds(&c.payload)
		got := len(plan) > 0 && plan[0].Contains(types.ActionPreprocess)
		if got != c.want {
			t.Errorf("%s: first round contains preprocess = %v, want %v", c.name, got, c.want)
		}
	}

	// The round is first, never later: it rewrites the bytes the following
	// actions read.
	p := base
	p.PreprocessMode = types.PreprocessAuto
	plan := selectImageActionRounds(&p)
	if len(plan) < 2 || !plan[0].Contains(types.ActionPreprocess) {
		t.Fatalf("preprocess must be the first round, got %v", plan)
	}
	for _, round := range plan[1:] {
		if round.Contains(types.ActionPreprocess) {
			t.Errorf("preprocess appears in a later round: %v", plan)
		}
	}
}

func TestPreprocessRoundIsSkippedWhenNothingReadsThePage(t *testing.T) {
	// Straightening is wasted work when neither OCR nor observation will look
	// at the result, so the round is not even scheduled. The one way to reach
	// that state is turning both of the page-reading actions off: observation
	// follows ImageAttrsEnabled, so it cannot be off in attribute mode.
	p := types.ImageMultimodalPayload{
		EnableCaption:  true,
		EnableOCR:      false,
		PreprocessMode: types.PreprocessAuto,
	}
	for _, round := range selectImageActionRounds(&p) {
		if round.Contains(types.ActionPreprocess) {
			t.Fatalf("preprocess scheduled with OCR and observation both off: %v", round)
		}
	}
}

func TestRunImagePreprocessKeepsOriginalOnEveryNonOKOutcome(t *testing.T) {
	original := []byte("original-jpeg-bytes")

	cases := []struct {
		name     string
		reader   *fakeDocReader
		wantText string
		wantKept bool
	}{
		{
			name:     "engine declines the page",
			reader:   &fakeDocReader{fallback: true},
			wantText: "fallback",
			wantKept: true,
		},
		{
			name:     "engine returns no bytes without saying why",
			reader:   &fakeDocReader{},
			wantText: "fallback",
			wantKept: true,
		},
		{
			name:     "transport fault",
			reader:   &fakeDocReader{err: errors.New("connection refused")},
			wantText: "error",
			wantKept: true,
		},
		{
			// The transport wraps the gRPC error with %w, which is why the
			// classification has to unwrap before reading the code.
			name: "parser image predates the RPC",
			reader: &fakeDocReader{err: fmt.Errorf("gRPC PreprocessImage failed: %w",
				status.Error(codes.Unimplemented, "unknown method PreprocessImage"))},
			wantText: "unsupported",
			wantKept: true,
		},
		{
			name:     "no document service configured",
			reader:   nil,
			wantText: "unavailable",
			wantKept: true,
		},
		{
			name:     "engine returns a straightened page",
			reader:   &fakeDocReader{rectified: []byte("straight")},
			wantText: "ok",
			wantKept: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &ImageMultimodalService{}
			if c.reader != nil {
				s.docReader = c.reader
			}
			img := append([]byte(nil), original...)
			out := types.JSONMap{}

			s.runImagePreprocess(context.Background(), &img, out)

			if got := out["preprocess_result"]; got != c.wantText {
				t.Errorf("preprocess_result = %v, want %q", got, c.wantText)
			}
			kept := string(img) == string(original)
			if kept != c.wantKept {
				t.Errorf("original bytes kept = %v, want %v (now %q)", kept, c.wantKept, img)
			}
			if c.wantKept && c.reader != nil && c.reader.calls == 0 {
				t.Error("the engine was never asked, so this case does not test its verdict")
			}
		})
	}
}

func TestRunImagePreprocessSkipsEmptyImage(t *testing.T) {
	reader := &fakeDocReader{rectified: []byte("should-not-be-used")}
	s := &ImageMultimodalService{docReader: reader}
	img := []byte{}
	out := types.JSONMap{}

	s.runImagePreprocess(context.Background(), &img, out)

	if got := out["preprocess_result"]; got != "skipped_empty" {
		t.Errorf("preprocess_result = %v, want skipped_empty", got)
	}
	if reader.calls != 0 {
		t.Errorf("an empty image must not be sent to the engine, got %d calls", reader.calls)
	}
	if len(img) != 0 {
		t.Errorf("image changed to %q", img)
	}
}

func TestRunImagePreprocessRecordsTheSizeChange(t *testing.T) {
	original := []byte("a-longer-original-photograph")
	rectified := []byte("crop")
	s := &ImageMultimodalService{docReader: &fakeDocReader{rectified: rectified}}
	img := append([]byte(nil), original...)
	out := types.JSONMap{}

	s.runImagePreprocess(context.Background(), &img, out)

	if string(img) != string(rectified) {
		t.Errorf("image = %q, want the straightened bytes", img)
	}
	if got, want := out["preprocess_bytes_before"], len(original); got != want {
		t.Errorf("preprocess_bytes_before = %v, want %d", got, want)
	}
	if got, want := out["preprocess_bytes_after"], len(rectified); got != want {
		t.Errorf("preprocess_bytes_after = %v, want %d", got, want)
	}
}

func TestImagePipelinePreprocessingCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name      string
		payload   types.ImageMultimodalPayload
		wantCalls int
	}{
		{"old caption-only task", types.ImageMultimodalPayload{EnableCaption: true}, 0},
		{"old OCR-only task", types.ImageMultimodalPayload{EnableOCR: true}, 1},
		{"manual caption only", types.ImageMultimodalPayload{
			ImagePipelineID:     types.ImagePipelineDefault,
			EnableOCR:           true,
			ImagePipelineParams: map[string]any{captionFieldKeyEnableOCR: false},
		}, 0},
		{"smart observation", types.ImageMultimodalPayload{ImagePipelineID: types.ImagePipelineSmartOCR}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &fakeDocReader{rectified: []byte("crop")}
			svc := &ImageMultimodalService{docReader: reader}
			p := tc.payload
			p.PreprocessMode = types.PreprocessAuto
			pipeline := selectImagePipeline(&p)
			r := &runContext{
				payload: &p, pipelineID: string(pipeline.ID()), params: p.ImagePipelineParams,
				declared: pipeline.Fields(), imageBytes: []byte("original"), out: types.JSONMap{},
			}
			svc.prepareImagePipeline(t.Context(), r)
			if reader.calls != tc.wantCalls {
				t.Errorf("preprocess calls=%d, want %d", reader.calls, tc.wantCalls)
			}
			if p.ImagePipelineID == "" && (r.BoolParam(captionFieldKeyEnableCaption) != p.EnableCaption ||
				r.BoolParam(captionFieldKeyEnableOCR) != p.EnableOCR) {
				t.Errorf("lost legacy switches: %v", r.params)
			}
		})
	}
}
