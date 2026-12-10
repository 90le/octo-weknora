package docparser

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/types"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// simpleFormats lists file extensions that Go can handle without the Python service.
var simpleFormats = map[string]bool{
	"md": true, "markdown": true, "mdx": true,
	"txt": true, "text": true,
	"csv":  true,
	"json": true,
}

var imageFormats = map[string]bool{
	"jpg": true, "jpeg": true, "png": true, "gif": true,
	"bmp": true, "tiff": true, "webp": true,
}

var audioFormats = map[string]bool{
	"mp3": true, "wav": true, "m4a": true, "flac": true, "ogg": true, "aac": true,
}

func init() {
	for k := range imageFormats {
		simpleFormats[k] = true
	}
	for k := range audioFormats {
		simpleFormats[k] = true
	}
}

// IsSimpleFormat returns true if the file type can be handled by the Go SimpleFormatReader.
func IsSimpleFormat(fileType string) bool {
	return simpleFormats[strings.ToLower(strings.TrimPrefix(fileType, "."))]
}

// SimpleFormatReader handles simple file formats and images directly in Go,
// bypassing the Python docreader service.
type SimpleFormatReader struct{}

// Read reads simple format files and returns markdown.
func (b *SimpleFormatReader) Read(ctx context.Context, req *types.ReadRequest) (*types.ReadResult, error) {
	ft := strings.ToLower(strings.TrimPrefix(req.FileType, "."))
	if ft == "" {
		ft = strings.TrimPrefix(strings.ToLower(filepath.Ext(req.FileName)), ".")
	}

	switch {
	case ft == "md" || ft == "markdown" || ft == "mdx":
		return &types.ReadResult{MarkdownContent: string(decodeText(req.FileContent))}, nil
	case ft == "txt" || ft == "text":
		return &types.ReadResult{MarkdownContent: string(decodeText(req.FileContent))}, nil
	case ft == "csv":
		md, err := csvToMarkdownContext(ctx, decodeText(req.FileContent))
		if err != nil {
			return nil, fmt.Errorf("csv conversion failed: %w", err)
		}
		return &types.ReadResult{MarkdownContent: md}, nil
	case ft == "json":
		md, err := jsonToMarkdown(req.FileContent)
		if err != nil {
			return nil, fmt.Errorf("json conversion failed: %w", err)
		}
		return &types.ReadResult{MarkdownContent: md}, nil
	case imageFormats[ft]:
		return imageToResult(req.FileName, req.FileContent), nil
	case audioFormats[ft]:
		return audioToResult(req.FileName, req.FileContent), nil
	default:
		return nil, fmt.Errorf("unsupported simple format: %s", ft)
	}
}

// imageToResult wraps a standalone image as a markdown image reference with
// the raw bytes in ImageRefs, matching Python ImageParser behaviour.
func imageToResult(fileName string, data []byte) *types.ReadResult {
	if fileName == "" {
		fileName = "image.png"
	}
	markdown, refPath := originalImageMarkdown(fileName)
	mime := http.DetectContentType(data)

	return &types.ReadResult{
		MarkdownContent: markdown,
		ImageRefs: []types.ImageRef{
			{
				Filename:    fileName,
				OriginalRef: refPath,
				MimeType:    mime,
				ImageData:   data,
				IsOriginal:  true,
			},
		},
	}
}

// originalImageMarkdown keeps a filename from changing Markdown syntax. The
// destination is also the exact lookup key used by ImageResolver.
func originalImageMarkdown(fileName string) (markdown, refPath string) {
	refPath = "images/" + url.PathEscape(fileName)
	alt := markdownImageAltReplacer.Replace(fileName)
	return fmt.Sprintf("![%s](%s)", alt, refPath), refPath
}

var markdownImageAltReplacer = strings.NewReplacer(
	`\`, `\\`, "[", `\[`, "]", `\]`, "\r\n", " ", "\r", " ", "\n", " ",
)

// IsImageFormat returns true if the file type is a recognized image format.
func IsImageFormat(fileType string) bool {
	return imageFormats[strings.ToLower(strings.TrimPrefix(fileType, "."))]
}

// IsAudioFormat returns true if the file type is a recognized audio format.
func IsAudioFormat(fileType string) bool {
	return audioFormats[strings.ToLower(strings.TrimPrefix(fileType, "."))]
}

// audioToResult wraps a standalone audio file. The actual transcription is
// handled by the ASR model in the knowledge service pipeline. Here we just
// return a placeholder markdown with the raw bytes preserved for upstream
// processing.
func audioToResult(fileName string, data []byte) *types.ReadResult {
	if fileName == "" {
		fileName = "audio.mp3"
	}
	// Return a placeholder; the knowledge service will replace this with
	// the ASR transcription result.
	return &types.ReadResult{
		MarkdownContent: fmt.Sprintf("[Audio file: %s]", fileName),
		IsAudio:         true,
		AudioData:       data,
	}
}

// ensureOriginalImageRef checks whether the input file is an image and, if the
// returned markdown does not already contain a markdown image reference for it,
// prepends one and appends the raw bytes to imageRefs. This guarantees that
// when MinerU OCRs a standalone image, the downstream chunks still carry the
// original image link for retrieval display.
func ensureOriginalImageRef(req *types.ReadRequest, mdContent string, imageRefs []types.ImageRef) (string, []types.ImageRef) {
	ft := strings.ToLower(strings.TrimPrefix(req.FileType, "."))
	if ft == "" {
		ft = strings.TrimPrefix(strings.ToLower(filepath.Ext(req.FileName)), ".")
	}
	if !imageFormats[ft] {
		return mdContent, imageRefs
	}
	if len(req.FileContent) == 0 {
		return mdContent, imageRefs
	}

	fileName := req.FileName
	if fileName == "" {
		fileName = "image." + ft
	}
	imgLine, refPath := originalImageMarkdown(fileName)

	if strings.Contains(mdContent, "images/"+fileName) || strings.Contains(mdContent, refPath) {
		return mdContent, imageRefs
	}

	if strings.TrimSpace(mdContent) == "" {
		mdContent = imgLine
	} else {
		mdContent = imgLine + "\n\n" + mdContent
	}

	mime := http.DetectContentType(req.FileContent)
	imageRefs = append(imageRefs, types.ImageRef{
		Filename:    fileName,
		OriginalRef: refPath,
		MimeType:    mime,
		ImageData:   req.FileContent,
		IsOriginal:  true,
	})

	return mdContent, imageRefs
}

func csvToMarkdownContext(ctx context.Context, data []byte) (string, error) {
	// Excel's "CSV UTF-8" export starts the file with a byte order mark.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	// Rows may differ in length. The default, the first row's length, made
	// one short or long row fail the whole file.
	reader.FieldsPerRecord = -1

	// Read row by row rather than with ReadAll: a pathological file can hold
	// millions of rows, and a cancelled task must not keep parsing to the end.
	records := make([][]string, 0, 256)
	var width int
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		records = append(records, record)
		width = max(width, len(record))
	}
	if len(records) == 0 {
		return "", nil
	}

	// Padding every row out to the widest row amplifies a ragged file
	// quadratically: a few wide rows among many narrow ones turn
	// rows × columns cells into output. Budget the exact rendered size
	// before building the table and reject the blowup with an error
	// instead of allocating it.
	if size := projectedCSVTableSize(records, width); size > maxCSVMarkdownBytes {
		return "", fmt.Errorf(
			"%w: it would render %d bytes (padding %d rows to %d columns) from %d bytes of input; "+
				"the conversion limit is %d bytes — flatten or split the file before uploading",
			ErrCSVMarkdownTooLarge,
			size, len(records), width, len(data), maxCSVMarkdownBytes,
		)
	}

	var sb strings.Builder
	writeRow := func(record []string) {
		cells := make([]string, width)
		for i, cell := range record {
			cells[i] = csvCellReplacer.Replace(cell)
		}
		sb.WriteString("| ")
		sb.WriteString(strings.Join(cells, " | "))
		sb.WriteString(" |\n")
	}

	// Header row
	writeRow(records[0])

	// Separator
	sb.WriteString("|")
	for range width {
		sb.WriteString(" --- |")
	}
	sb.WriteString("\n")

	// Data rows
	for _, row := range records[1:] {
		writeRow(row)
	}

	return sb.String(), nil
}

// maxCSVMarkdownBytes caps the rendered size of one CSV upload's table.
// A legitimate conversion renders roughly the input size plus table
// syntax, and uploads default to 50 MB (MAX_FILE_SIZE_MB), so a table
// anywhere near 64 MB means widest-row padding is amplifying a
// pathological file rather than preserving its fields.
const maxCSVMarkdownBytes = 64 << 20

// projectedCSVTableSize returns the exact byte length of the GFM table
// csvToMarkdown renders for these records padded to width cells —
// including the escaping csvCellReplacer applies — without allocating
// the output.
func projectedCSVTableSize(records [][]string, width int) int64 {
	// A rendered row is "| " + width cells joined by " | " + " |\n";
	// the separator line is "|" + width times " --- |" + "\n".
	total := int64(len("|") + width*len(" --- |") + len("\n"))
	for _, record := range records {
		total += int64(len("| ") + len(" |\n") + 3*(width-1))
		for _, cell := range record {
			n, _ := csvCellReplacer.WriteString(io.Discard, cell)
			total += int64(n)
		}
	}
	return total
}

// ErrCSVMarkdownTooLarge marks a permanent rejection: the rendered table would
// exceed the conversion budget, and the same bytes can never produce less.
// Callers detect it with errors.Is and stop retrying.
var ErrCSVMarkdownTooLarge = errors.New("csv table is too large to render")

// decodeText returns a text file as UTF-8. Windows tools often save text in
// another encoding: UTF-16 with a byte order mark (Notepad's "Unicode"), or
// the code page of a Chinese locale, GBK, which Excel also writes for "CSV
// (Comma delimited)". Taken as UTF-8, such a file reached the index as
// invalid bytes. The order follows decode_bytes in docreader/utils/endecode.py,
// which docreader's Markdown parser reads text with: UTF-8, then GB18030 (a
// superset of GBK and GB2312), then Windows-1252, then Latin-1, which decodes
// any byte. Windows-1252 comes before Latin-1 because the two differ only in
// bytes 0x80-0x9F: Latin-1 reads them as control characters where Windows-1252
// has the curly quotes, dashes and euro sign. A UTF-8 file, byte order mark
// included, is returned unchanged.
func decodeText(data []byte) []byte {
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		if text, err := unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM).NewDecoder().Bytes(data); err == nil {
			return text
		}
	}
	if utf8.Valid(data) {
		return data
	}
	// The decoder writes U+FFFD for a byte sequence GB18030 does not define
	// instead of failing, so that marks a file in some other encoding.
	text, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err == nil && !bytes.ContainsRune(text, utf8.RuneError) {
		return text
	}
	// Windows-1252 leaves five bytes undefined and writes U+FFFD for them;
	// Latin-1 then reads the file.
	text, err = charmap.Windows1252.NewDecoder().Bytes(data)
	if err == nil && !bytes.ContainsRune(text, utf8.RuneError) {
		return text
	}
	text, _ = charmap.ISO8859_1.NewDecoder().Bytes(data)
	return text
}

// csvCellReplacer escapes what would end a GFM table cell or row: a pipe, and
// the line breaks of a quoted multi-line field. They become <br />, as the
// html-to-markdown table plugin writes them.
// Escape existing backslashes too, so a literal backslash before a pipe does
// not consume the pipe's escape and turn it back into a column separator.
var csvCellReplacer = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r\n", "<br />", "\n", "<br />", "\r", "<br />")

// csvToMarkdown renders a CSV without cancellation. The streaming reader uses
// csvToMarkdownContext; this wrapper keeps the conversion unit-testable on its
// own and is what the size-limit tests exercise.
func csvToMarkdown(data []byte) (string, error) {
	return csvToMarkdownContext(context.Background(), data)
}
