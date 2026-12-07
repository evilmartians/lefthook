package logger_test

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/evilmartians/lefthook/v2/internal/logger"
)

func TestIndentWriter_Write(t *testing.T) {
	for name, tt := range map[string]struct {
		writes []string
		want   string
	}{
		"empty": {
			writes: []string{"", ""},
			want:   "",
		},
		"single-line": {
			writes: []string{"hello"},
			want:   "  hello",
		},
		"multiple-writes": {
			writes: []string{"hell", "", "o"},
			want:   "  hello",
		},
		"multiple-lines": {
			writes: []string{"first\nsecond"},
			want:   "  first\n  second",
		},
		"empty-lines": {
			writes: []string{"\n\n"},
			want:   "\n  \n  ",
		},
		"newline-boundary": {
			writes: []string{"first\n", "", "second\n", "third"},
			want:   "  first\n  second\n  third",
		},
		"crlf": {
			writes: []string{"first\r\nsecond\r\n"},
			want:   "  first\r\n  second\r\n  ",
		},
		"split-crlf": {
			writes: []string{"first\r", "\nsecond"},
			want:   "  first\r\n  second",
		},
		"carriage-return": {
			writes: []string{"first\rsecond"},
			want:   "  first\r  second",
		},
		"split-carriage-return": {
			writes: []string{"first\r", "", "second"},
			want:   "  first\r  second",
		},
		"trailing-carriage-return": {
			writes: []string{"first\r"},
			want:   "  first\r",
		},
		"cursor-reset": {
			writes: []string{"first\x1b[1Gsecond"},
			want:   "  first\x1b[1G  second",
		},
		"split-cursor-reset": {
			writes: []string{"first\x1b[", "", "1Gsecond"},
			want:   "  first\x1b[1Gsecond",
		},
		"trailing-cursor-reset": {
			writes: []string{"first\x1b[1G", "second"},
			want:   "  first\x1b[1Gsecond",
		},
		"other-escape": {
			writes: []string{"\x1b[31mred\x1b[0m\x1b[2G"},
			want:   "  \x1b[31mred\x1b[0m\x1b[2G",
		},
		"unicode": {
			writes: []string{"привет\n世界"},
			want:   "  привет\n  世界",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			writer := logger.NewIndentWriter(&output)

			for _, data := range tt.writes {
				n, err := writer.Write([]byte(data))
				if err != nil {
					t.Errorf("Write(%q) error = %v, want nil", data, err)
				}
				if n != len(data) {
					t.Errorf("Write(%q) n = %d, want %d", data, n, len(data))
				}
			}

			if output.String() != tt.want {
				t.Errorf("Write() output = %q, want %q", output.String(), tt.want)
			}
		})
	}
}

func TestIndentWriter_WriteSplit(t *testing.T) {
	for name, tt := range map[string]struct {
		input string
		want  string
	}{
		"crlf": {
			input: "one\r\ntwo",
			want:  "  one\r\n  two",
		},
		"carriage-return": {
			input: "one\rtwo",
			want:  "  one\r  two",
		},
		// "cursor-reset": {
		// 	input: "one\x1b[1Gtwo",
		// 	want:  "  one\x1b[1G  two",
		// },
		"other-escape": {
			input: "one\x1b[31mtwo",
			want:  "  one\x1b[31mtwo",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for split := 0; split <= len(tt.input); split++ {
				t.Run(strconv.Itoa(split), func(t *testing.T) {
					var output bytes.Buffer
					writer := logger.NewIndentWriter(&output)

					for _, data := range []string{tt.input[:split], tt.input[split:]} {
						n, err := writer.Write([]byte(data))
						if err != nil {
							t.Errorf("Write(%q) error = %v, want nil", data, err)
						}
						if n != len(data) {
							t.Errorf("Write(%q) n = %d, want %d", data, n, len(data))
						}
					}

					if output.String() != tt.want {
						t.Errorf("Write() output = %q, want %q", output.String(), tt.want)
					}
				})
			}
		})
	}
}
