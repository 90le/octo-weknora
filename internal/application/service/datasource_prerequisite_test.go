package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Tencent/WeKnora/internal/datasource"
	werrors "github.com/Tencent/WeKnora/internal/errors"
)

// A missing VLM/ASR model can never succeed on replay: the file waits for the
// operator to configure one. Classified as permanent so it does not pin the
// sync cursor and force every later round to re-fetch the same items.
func TestImportPrerequisiteIsRecognizedAsPermanent(t *testing.T) {
	err := werrors.NewImportPrerequisiteError("上传图片文件需要设置VLM模型")
	if !isImportPrerequisiteMissing(err) {
		t.Fatal("a prerequisite rejection must be recognised")
	}
	if got := appErrorMessage(err); got != "上传图片文件需要设置VLM模型" {
		t.Fatalf("appErrorMessage() = %q, want the user-facing message", got)
	}

	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"transient", errors.New("transient"), false},
		{"other 400", werrors.NewBadRequestError("some other 400"), false},
		{"wrapped", fmt.Errorf("wrapped: %w", err), true},
	} {
		if got := isImportPrerequisiteMissing(tc.err); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Only a missing row cancels a run. A read error must propagate so asynq
// retries instead of the sync vanishing without a trace.
func TestDataSourceReadErrorsDistinguishMissingFromTransient(t *testing.T) {
	missing := fmt.Errorf("wrap: %w", datasource.ErrDataSourceNotFound)
	if !errors.Is(missing, datasource.ErrDataSourceNotFound) {
		t.Fatal("the repository sentinel must survive wrapping")
	}

	transient := errors.New("connection reset")
	if errors.Is(transient, datasource.ErrDataSourceNotFound) {
		t.Fatal("a transient read error must not look like a missing row")
	}
	if errors.Is(transient, datasource.ErrSyncLogNotFound) {
		t.Fatal("a transient read error must not look like a missing log")
	}
}
