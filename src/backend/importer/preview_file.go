package importer

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"datamancer/src/backend/domain"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

func openDelimited(source domain.DatasetSource, limit int64) (*RowStream, error) {
	options := source.Import
	if options == nil {
		options = &domain.FileImportOptions{}
	}
	separator := ','
	if strings.EqualFold(filepath.Ext(source.FilePath), ".tsv") {
		separator = '\t'
	}
	if options.Delimiter != "" {
		if !strings.Contains(",;\t|", options.Delimiter) || len(options.Delimiter) != 1 {
			return nil, fmt.Errorf("select comma, semicolon, tab or pipe as the delimiter")
		}
		separator = rune(options.Delimiter[0])
	}
	header := 1
	if options.HeaderRow != nil {
		header = *options.HeaderRow
	}
	if header < 0 || header > 100 {
		return nil, fmt.Errorf("header row must be between 0 (none) and 100")
	}
	file, err := os.Open(source.FilePath)
	if err != nil {
		return nil, err
	}
	stream := &RowStream{Name: filepath.Base(source.FilePath), closers: []func() error{file.Close}}
	var reader io.Reader = file
	if limit > 0 {
		reader = io.LimitReader(file, limit)
	}
	switch options.Encoding {
	case "", "utf-8":
		reader = transform.NewReader(newUTF8Reader(reader, limit > 0), unicode.UTF8BOM.NewDecoder())
	case "windows-1252":
		reader = transform.NewReader(reader, charmap.Windows1252.NewDecoder())
	case "utf-16le":
		reader = transform.NewReader(reader, unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder())
	default:
		file.Close()
		return nil, fmt.Errorf("unsupported encoding %q", options.Encoding)
	}
	r := csv.NewReader(bufio.NewReader(reader))
	r.Comma, r.FieldsPerRecord = separator, -1
	var first []string
	for range max(1, header) {
		first, err = r.Read()
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("read header or first record: %w", err)
		}
	}
	if header == 0 {
		stream.columns = uniqueColumns(make([]string, len(first)))
	} else {
		stream.columns = uniqueColumns(first)
	}
	r.FieldsPerRecord = len(first)
	stream.next = func() ([]any, error) {
		var record []string
		if header == 0 && first != nil {
			record, first = first, nil
		} else {
			record, err = r.Read()
			if err != nil {
				return nil, err
			}
		}
		values := make([]any, len(record))
		for i, value := range record {
			if value != "" {
				values[i] = value
			}
		}
		return values, nil
	}
	return stream, nil
}

type ImportPreview struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Sheets  []string `json:"sheets,omitempty"`
}

// PreviewFile uses the configured import reader without publishing a snapshot.
func PreviewFile(ctx context.Context, source domain.DatasetSource) (ImportPreview, error) {
	preview := ImportPreview{Rows: [][]any{}}
	var stream *RowStream
	var err error
	switch strings.ToLower(filepath.Ext(source.FilePath)) {
	case ".csv", ".tsv":
		const maxPreviewBytes = 1 << 20
		stream, err = openDelimited(source, maxPreviewBytes)
	case ".xlsx":
		file, err := excelize.OpenFile(source.FilePath, excelize.Options{UnzipSizeLimit: 4 << 30, UnzipXMLSizeLimit: 16 << 20})
		if err != nil {
			return preview, err
		}
		preview.Sheets = file.GetSheetList()
		file.Close()
		stream, err = OpenStream(ctx, source)
		if err != nil {
			return preview, err
		}
	default:
		return preview, fmt.Errorf("preview options are supported for CSV, TSV and XLSX")
	}
	if err != nil {
		return preview, err
	}
	defer stream.Close()
	columns := stream.Columns()
	preview.Columns = columns[:min(40, len(columns))]
	for range 12 {
		if err := ctx.Err(); err != nil {
			return preview, err
		}
		row, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return preview, err
		}
		row = row[:min(len(row), len(preview.Columns))]
		for i, value := range row {
			if text, ok := value.(string); ok && len(text) > 200 {
				n := 200
				for !utf8.RuneStart(text[n]) {
					n--
				}
				row[i] = text[:n] + "…"
			}
		}
		preview.Rows = append(preview.Rows, row)
	}
	return preview, nil
}
