package logger

import (
	"bytes"
	"io"
)

var (
	doublespace = []byte{' ', ' '}
	CHASeq      = []byte("\x1b[1G") // NOTE: There are much more sequences that reset cursor position
)

type IndentWriter struct {
	writer      io.Writer
	prefix      []byte
	atLineStart bool
}

func NewIndentWriter(w io.Writer) *IndentWriter {
	return &IndentWriter{
		writer:      w,
		prefix:      doublespace,
		atLineStart: true,
	}
}

func (w *IndentWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	prevWrite := 0

	if w.atLineStart {
		if _, err := w.writer.Write(w.prefix); err != nil {
			return 0, err
		}
		w.atLineStart = false
	}

	for i, b := range data {
		if b == '\r' && i+1 < len(data) && data[i+1] != '\n' {
			if _, err := w.writer.Write(data[prevWrite : i+1]); err != nil {
				return 0, err
			}
			if _, err := w.writer.Write(w.prefix); err != nil {
				return 0, err
			}
			prevWrite = i + 1
			continue
		}

		// RISK: a sequence can be divided between two Write() invocations
		if b == CHASeq[0] && i+len(CHASeq) < len(data) && bytes.Equal(data[i:i+len(CHASeq)], CHASeq) {
			if _, err := w.writer.Write(data[prevWrite : i+len(CHASeq)]); err != nil {
				return 0, err
			}
			if _, err := w.writer.Write(w.prefix); err != nil {
				return 0, err
			}
			prevWrite = i + len(CHASeq)
			continue
		}

		if b == '\n' {
			if _, err := w.writer.Write(data[prevWrite : i+1]); err != nil {
				return 0, err
			}
			if _, err := w.writer.Write(w.prefix); err != nil {
				return 0, err
			}
			prevWrite = i + 1
		}
	}

	if prevWrite < len(data) {
		if _, err := w.writer.Write(data[prevWrite:]); err != nil {
			return 0, err
		}
		w.atLineStart = data[len(data)-1] == '\n'
	}

	return len(data), nil
}
