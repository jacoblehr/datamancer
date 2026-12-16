package importer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"datamancer/src/backend/domain"
)

func TestUTF8ReaderRejectsInvalidBytes(t *testing.T) {
	valid := []byte("naïve,café,日本\n")
	for _, reader := range []io.Reader{bytes.NewReader(valid), iotest.OneByteReader(bytes.NewReader(valid))} {
		got, err := io.ReadAll(newUTF8Reader(reader, false))
		if err != nil || !bytes.Equal(got, valid) {
			t.Fatalf("valid text: %q %v", got, err)
		}
	}
	latin1 := []byte("id,name\n1,caf\xe9\n")
	_, err := io.ReadAll(newUTF8Reader(iotest.OneByteReader(bytes.NewReader(latin1)), false))
	var invalid ErrInvalidUTF8
	if !errors.As(err, &invalid) || invalid.Offset != 13 {
		t.Fatalf("latin-1 byte: %v", err)
	}
	cut := []byte("ok \xe6\x97") // first two bytes of 日
	if got, err := io.ReadAll(newUTF8Reader(bytes.NewReader(cut), true)); err != nil || string(got) != "ok " {
		t.Fatalf("truncated preview: %q %v", got, err)
	}
	if _, err := io.ReadAll(newUTF8Reader(bytes.NewReader(cut), false)); !errors.As(err, &invalid) {
		t.Fatalf("incomplete sequence at EOF: %v", err)
	}
}

func TestDelimitedImportNeedsTheRightEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "latin1.tsv")
	if err := os.WriteFile(path, []byte("id\tname\n1\tcaf\xe9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(encoding string) ([]any, error) {
		source := domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path, Import: &domain.FileImportOptions{Encoding: encoding}}
		stream, err := OpenStream(context.Background(), source)
		if err != nil {
			return nil, err
		}
		defer stream.Close()
		return stream.Next()
	}
	var invalid ErrInvalidUTF8
	if _, err := read(""); !errors.As(err, &invalid) {
		t.Fatalf("latin-1 read as UTF-8: %v", err)
	}
	row, err := read("windows-1252")
	if err != nil || row[1] != "café" {
		t.Fatalf("windows-1252: %v %v", row, err)
	}
}
