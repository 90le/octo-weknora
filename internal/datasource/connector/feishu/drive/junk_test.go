package drive

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/datasource/connector/feishu/core"
)

func TestIsSystemJunkFileName(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{".DS_Store", true},
		{".ds_store", true},
		{"Thumbs.db", true},
		{"thumbs.DB", true},
		{"desktop.ini", true},
		{"  desktop.ini  ", true},
		{"._report.pdf", true},
		{"~$budget.xlsx", true},
		{"report.pdf", false},
		{"报告.docx", false},
		{"my.notes.txt", false},
		{"thumbnails", false},
		{"", false},
	} {
		if got := isSystemJunkFileName(tc.name); got != tc.want {
			t.Errorf("isSystemJunkFileName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A junk file must not reach the export call at all: Fetch gets a nil client,
// so any path that tried to use it would panic instead of returning cleanly.
func TestFetchSkipsSystemJunkWithoutContactingTheAPI(t *testing.T) {
	ops := driveOps{}
	items, err := ops.Fetch(t.Context(), nil, core.DriveFile{Token: "t", Name: ".DS_Store"}, "resource", false)
	if err != nil {
		t.Fatalf("Fetch() error = %v, want nil", err)
	}
	if len(items) != 0 {
		t.Fatalf("Fetch() returned %d items, want 0", len(items))
	}
}
