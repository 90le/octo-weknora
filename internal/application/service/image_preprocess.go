package service

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

// preprocessTimeout bounds one straightening call. It is the caller's deadline,
// not the task's: the docreader service has its own per-call limit, but a
// document service that hangs must not hold this image's worker until the whole
// document's budget is gone. On expiry the verdict is "keep the original bytes",
// which is what every other failure already resolves to.
const preprocessTimeout = time.Minute

// isUnimplemented reports whether err is gRPC's "no such method".
//
// The transport wraps the call error with %w, so status.Code on the outer error
// sees Unknown; the status must be unwrapped first.
func isUnimplemented(err error) bool {
	if status.Code(err) == codes.Unimplemented {
		return true
	}
	type grpcStatus interface{ GRPCStatus() *status.Status }
	var s grpcStatus
	if errors.As(err, &s) {
		return s.GRPCStatus().Code() == codes.Unimplemented
	}
	return false
}

// runImagePreprocess straightens the photographed page in imgBytes, in place.
//
// Every outcome other than a successful crop is a no-op: the original bytes
// stay, and OCR reads the photograph exactly as it would have without this
// round. That is why there is no second code path for failure — the trace
// records why the page was kept, and nothing downstream has to know whether
// straightening ran at all.
func (s *ImageMultimodalService) runImagePreprocess(
	ctx context.Context, imgBytes *[]byte, out types.JSONMap,
) {
	if s.docReader == nil {
		// No document service configured (HTTP reader, or the app started
		// without one): there is no engine to ask.
		out["preprocess_result"] = "unavailable"
		return
	}
	if len(*imgBytes) == 0 {
		out["preprocess_result"] = "skipped_empty"
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, preprocessTimeout)
	defer cancel()

	rectified, fallback, err := s.docReader.PreprocessImage(callCtx, *imgBytes)
	switch {
	case err != nil && isUnimplemented(err):
		// A docreader image built before this RPC existed answers
		// Unimplemented. That is a deployment state, not a fault: the switch is
		// on but the service behind it is older, and every image would log a
		// warning until the image is rebuilt. Recorded once per image in the
		// trace, at info level, where the mismatch is visible without noise.
		logger.Infof(ctx, "[ImageMultimodal] Document service has no PreprocessImage RPC; "+
			"page straightening is unavailable until the parser image is rebuilt")
		out["preprocess_result"] = "unsupported"
	case err != nil:
		// Any other transport fault says something is wrong with the deployment,
		// unlike "not a page worth fixing".
		logger.Warnf(ctx, "[ImageMultimodal] Page straightening failed, keeping the original: %v", err)
		out["preprocess_result"] = "error"
		out["preprocess_error"] = err.Error()
	case fallback, len(rectified) == 0:
		out["preprocess_result"] = "fallback"
	default:
		out["preprocess_bytes_before"] = len(*imgBytes)
		out["preprocess_bytes_after"] = len(rectified)
		out["preprocess_result"] = "ok"
		*imgBytes = rectified
	}
}
