package importer

import (
	"fmt"
	"io"
	"unicode/utf8"
)

// utf8Reader passes bytes through and fails at the first invalid UTF-8
// sequence instead of letting a decoder replace it with U+FFFD, which would
// silently change the data (typically a Windows-1252 file read as UTF-8).
// With truncated set, an incomplete sequence at EOF is dropped rather than
// rejected (a preview cut at a byte limit).
type utf8Reader struct {
	r         io.Reader
	truncated bool
	ready     []byte // validated bytes not yet returned
	carry     []byte // possibly incomplete sequence at the end of the last chunk
	offset    int64  // bytes validated so far
	err       error  // sticky error, returned once ready is drained
	chunk     []byte
}

func newUTF8Reader(r io.Reader, truncated bool) io.Reader {
	return &utf8Reader{r: r, truncated: truncated, chunk: make([]byte, 32<<10)}
}

// ErrInvalidUTF8 reports a file that is not valid UTF-8.
type ErrInvalidUTF8 struct{ Offset int64 }

func (e ErrInvalidUTF8) Error() string {
	return fmt.Sprintf("the file is not valid UTF-8 (byte %d); choose its encoding (for example windows-1252) in the import options", e.Offset)
}

func (u *utf8Reader) Read(p []byte) (int, error) {
	for len(u.ready) == 0 && u.err == nil {
		u.fill()
	}
	if len(u.ready) == 0 {
		return 0, u.err
	}
	n := copy(p, u.ready)
	u.ready = u.ready[n:]
	return n, nil
}

func (u *utf8Reader) fill() {
	n, err := u.r.Read(u.chunk)
	data := append(u.carry, u.chunk[:n]...)
	u.carry = nil
	valid := 0
	for valid < len(data) {
		if data[valid] < utf8.RuneSelf {
			valid++
			continue
		}
		r, size := utf8.DecodeRune(data[valid:])
		if r != utf8.RuneError || size > 1 {
			valid += size
			continue
		}
		if !utf8.FullRune(data[valid:]) {
			if err == nil {
				u.carry = append([]byte(nil), data[valid:]...) // completes on the next read
			} else if !u.truncated {
				u.err = ErrInvalidUTF8{Offset: u.offset + int64(valid)}
			}
			break
		}
		u.err = ErrInvalidUTF8{Offset: u.offset + int64(valid)}
		break
	}
	u.ready = data[:valid]
	u.offset += int64(valid)
	if u.err == nil && err != nil {
		u.err = err
	}
}
