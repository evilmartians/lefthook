package logger

import (
	"bytes"
	"io"
)

type IndentWriter struct {
	w      io.Writer
	prefix string
}

func NewIndentWriter(w io.Writer) *IndentWriter {
	return &IndentWriter{
		w:      w,
		prefix: "   ",
	}
}

func (w *IndentWriter) Write(data []byte) (int, error) {
	lines := bytes.SplitAfterSeq(data, []byte("\n"))

	for line := range lines {
		if len(line) > 0 {
			if _, err := io.WriteString(w.w, w.prefix); err != nil {
				return 0, err
			}
			if _, err := w.w.Write(line); err != nil {
				return 0, err
			}
		}
	}

	return len(data), nil
}
