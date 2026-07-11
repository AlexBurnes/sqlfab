package migration

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestColorize(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		color    string
		noColor  bool
		expected string
	}{
		{
			name:     "with color enabled",
			s:        "test",
			color:    red,
			noColor:  false,
			expected: red + "test" + reset,
		},
		{
			name:     "with NoColor enabled",
			s:        "test",
			color:    red,
			noColor:  true,
			expected: "test",
		},
		{
			name:     "empty color",
			s:        "test",
			color:    "",
			noColor:  false,
			expected: "test" + reset,
		},
		{
			name:     "empty string",
			s:        "",
			color:    red,
			noColor:  false,
			expected: red + "" + reset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Save original value
			originalNoColor := NoColor
			defer func() { NoColor = originalNoColor }()

			NoColor = tt.noColor

			result := colorize(tt.s, tt.color)
			if result != tt.expected {
				t.Errorf("colorize() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestLw(t *testing.T) {
	tests := []struct {
		name string
		msg  string
	}{
		{
			name: "warning message",
			msg:  "warning message",
		},
		{
			name: "empty warning",
			msg:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalNoColor := NoColor
			defer func() { NoColor = originalNoColor }()
			NoColor = true

			// Capture stdout
			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			lw(tt.msg)

			if err := w.Close(); err != nil {
				t.Fatalf("error closing: %v", err)
			}
			os.Stdout = oldStdout

			out, _ := io.ReadAll(r)

			if len(out) == 0 {
				t.Error("expected output but got none")
			}

			expected := "WARNING: " + tt.msg
			if !strings.Contains(string(out), expected) {
				t.Errorf("output %q does not contain %q", out, expected)
			}
		})
	}
}

func TestLe(t *testing.T) {
	tests := []struct {
		name string
		msg  string
	}{
		{
			name: "error message",
			msg:  "error message",
		},
		{
			name: "empty error",
			msg:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalNoColor := NoColor
			defer func() { NoColor = originalNoColor }()

			NoColor = true

			oldStderr := os.Stderr
			r, w, _ := os.Pipe()
			os.Stderr = w

			le(tt.msg)

			if err := w.Close(); err != nil {
				t.Fatalf("error closing: %v", err)
			}
			os.Stderr = oldStderr

			out, _ := io.ReadAll(r)
			output := string(out)

			expected := "ERROR: " + tt.msg + "\n"
			if output != expected {
				t.Errorf("le() output = %q, want %q", output, expected)
			}
		})
	}
}

func TestLd(t *testing.T) {
	tests := []struct {
		name         string
		debug        bool
		msg          string
		shouldOutput bool
	}{
		{
			name:         "debug message",
			debug:        true,
			msg:          "test message",
			shouldOutput: true,
		},
		{
			name:         "debug disabled",
			debug:        false,
			msg:          "test message",
			shouldOutput: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalDebug := Debug
			originalNoColor := NoColor
			defer func() {
				Debug = originalDebug
				NoColor = originalNoColor
			}()

			Debug = tt.debug
			NoColor = true

			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			ld(tt.msg)

			if err := w.Close(); err != nil {
				t.Fatalf("error closing: %v", err)
			}
			os.Stdout = oldStdout

			out, _ := io.ReadAll(r)

			if tt.shouldOutput && len(out) == 0 {
				t.Error("expected output but got none")
			}
			if !tt.shouldOutput && len(out) > 0 {
				t.Errorf("expected no output but got: %s", out)
			}

			if tt.shouldOutput && tt.debug {
				expected := "DEBUG: " + tt.msg
				if !strings.Contains(string(out), expected) {
					t.Errorf("output %q does not contain %q", out, expected)
				}
			}
		})
	}
}
