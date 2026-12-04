package tools

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestIsExcelStylesError(t *testing.T) {
	require.True(t, isExcelStylesError(errors.New("Invalid Input Error: Invalid xf entry in styles.xml")))
	require.True(t, isExcelStylesError(errors.New("failed reading xl/styles.xml")))
	require.False(t, isExcelStylesError(errors.New("file not found")))
	require.False(t, isExcelStylesError(nil))
}

func TestSanitizeExcelStylesCopyHandlesCorruptStylesXML(t *testing.T) {
	dir := t.TempDir()
	origPath := filepath.Join(dir, "orig.xlsx")
	corruptPath := filepath.Join(dir, "corrupt.xlsx")

	f := excelize.NewFile()
	require.NoError(t, f.SetSheetName("Sheet1", "Quotes"))
	require.NoError(t, f.SetSheetRow("Quotes", "A1", &[]interface{}{"Product", "Price"}))
	require.NoError(t, f.SetSheetRow("Quotes", "A2", &[]interface{}{"Media Studio", "10000"}))
	_, err := f.NewSheet("Notes")
	require.NoError(t, err)
	require.NoError(t, f.SetSheetRow("Notes", "A1", &[]interface{}{"Item", "Detail"}))
	require.NoError(t, f.SetSheetRow("Notes", "A2", &[]interface{}{"Version", "20261201"}))
	require.NoError(t, f.SaveAs(origPath))
	require.NoError(t, f.Close())

	// Replace xl/styles.xml with malformed XML to simulate broken third-party Excel exports.
	zr, err := zip.OpenReader(origPath)
	require.NoError(t, err)
	out, err := os.Create(corruptPath)
	require.NoError(t, err)
	zw := zip.NewWriter(out)
	for _, entry := range zr.File {
		hdr := entry.FileHeader
		w, createErr := zw.CreateHeader(&hdr)
		require.NoError(t, createErr)
		if strings.EqualFold(entry.Name, "xl/styles.xml") {
			_, writeErr := w.Write([]byte(`<styleSheet><cellXfs><xf numFmtId="bad" broken=`))
			require.NoError(t, writeErr)
			continue
		}
		rc, openErr := entry.Open()
		require.NoError(t, openErr)
		_, copyErr := io.Copy(w, rc)
		require.NoError(t, copyErr)
		require.NoError(t, rc.Close())
	}
	require.NoError(t, zw.Close())
	require.NoError(t, out.Close())
	require.NoError(t, zr.Close())

	cleanPath, err := sanitizeExcelStylesCopy(context.Background(), corruptPath, []string{"Quotes", "Notes"})
	require.NoError(t, err)
	defer func() { _ = os.Remove(cleanPath) }()

	reopened, err := excelize.OpenFile(cleanPath)
	require.NoError(t, err)
	defer func() { _ = reopened.Close() }()

	require.Equal(t, []string{"Quotes", "Notes"}, reopened.GetSheetList())
	rows, err := reopened.GetRows("Quotes")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"Product", "Price"}, {"Media Studio", "10000"}}, rows)
	noteRows, err := reopened.GetRows("Notes")
	require.NoError(t, err)
	require.Equal(t, [][]string{{"Item", "Detail"}, {"Version", "20261201"}}, noteRows)
}
