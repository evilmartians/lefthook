package logger

import (
	"bytes"
	"io"
)

var doublespace []byte = []byte{' ', ' '}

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
	lines := bytes.SplitAfterSeq(data, []byte("\n"))

	for line := range lines {
		if len(line) == 0 {
			continue
		}

		// Don't let \r break the indentation
		if line[0] == '\r' {
			if _, err := w.writer.Write(line[0:1]); err != nil {
				return 0, err
			}

			line = line[1:]
		}

		if w.atLineStart {
			if _, err := w.writer.Write(w.prefix); err != nil {
				return 0, err
			}
			w.atLineStart = false
		}

		if _, err := w.writer.Write(line); err != nil {
			return 0, err
		}

		if len(line) > 0 {
			w.atLineStart = line[len(line)-1] == '\n'
		}
	}

	return len(data), nil
}
