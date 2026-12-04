package tools

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

func isExcelStylesError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "styles.xml") || strings.Contains(msg, "invalid xf entry")
}

// sanitizeExcelStylesCopy builds a clean temporary .xlsx with valid styles.xml
// when DuckDB's read_xlsx rejects malformed OOXML style tables (e.g. WPS or
// third-party exports with invalid <xf> entries). Because LoadFromExcel reads
// with all_varchar=true, preserving cell values and sheet names is sufficient.
func sanitizeExcelStylesCopy(ctx context.Context, srcPath string, sheetNames []string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	book, openErr := openExcelizeIgnoringBrokenStyles(srcPath)
	if openErr != nil {
		return "", openErr
	}
	defer func() { _ = book.Close() }()

	targetSheets := sheetNames
	if len(targetSheets) == 0 {
		targetSheets = book.GetSheetList()
	}
	if len(targetSheets) == 0 {
		return "", fmt.Errorf("excel workbook contains no worksheets")
	}

	clean := excelize.NewFile()
	defer func() { _ = clean.Close() }()

	defaultSheet := clean.GetSheetName(0)
	createdAny := false
	for _, sheet := range targetSheets {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		rows, err := book.GetRows(sheet)
		if err != nil {
			return "", fmt.Errorf("read sheet %q: %w", sheet, err)
		}
		if !createdAny {
			if err := clean.SetSheetName(defaultSheet, sheet); err != nil {
				return "", fmt.Errorf("rename default sheet to %q: %w", sheet, err)
			}
			createdAny = true
		} else {
			if _, err := clean.NewSheet(sheet); err != nil {
				return "", fmt.Errorf("create sheet %q: %w", sheet, err)
			}
		}
		for rIdx, row := range rows {
			if rIdx%256 == 0 {
				if err := ctx.Err(); err != nil {
					return "", err
				}
			}
			if len(row) == 0 {
				continue
			}
			cell, err := excelize.CoordinatesToCellName(1, rIdx+1)
			if err != nil {
				return "", err
			}
			vals := make([]interface{}, len(row))
			for i, v := range row {
				vals[i] = v
			}
			if err := clean.SetSheetRow(sheet, cell, &vals); err != nil {
				return "", fmt.Errorf("write row %d of sheet %q: %w", rIdx+1, sheet, err)
			}
		}
	}

	tmp, err := os.CreateTemp(filepath.Dir(srcPath), "weknora-xlsx-clean-*.xlsx")
	if err != nil {
		tmp, err = os.CreateTemp("", "weknora-xlsx-clean-*.xlsx")
		if err != nil {
			return "", err
		}
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := clean.SaveAs(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

// openExcelizeIgnoringBrokenStyles first tries opening directly with excelize,
// and if malformed styles.xml trips excelize too, copies the zip without
// xl/styles.xml so excelize falls back to its built-in default stylesheet.
func openExcelizeIgnoringBrokenStyles(srcPath string) (*excelize.File, error) {
	if f, err := excelize.OpenFile(srcPath); err == nil {
		return f, nil
	}
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()

	tmp, err := os.CreateTemp("", "weknora-xlsx-nostyle-*.xlsx")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	zw := zip.NewWriter(tmp)
	for _, entry := range zr.File {
		if strings.EqualFold(entry.Name, "xl/styles.xml") {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return nil, err
		}
		hdr := entry.FileHeader
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			_ = rc.Close()
			_ = zw.Close()
			_ = tmp.Close()
			return nil, err
		}
		if _, err := io.Copy(w, rc); err != nil {
			_ = rc.Close()
			_ = zw.Close()
			_ = tmp.Close()
			return nil, err
		}
		if err := rc.Close(); err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	return excelize.OpenFile(tmpPath)
}
