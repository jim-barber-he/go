package util_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/jim-barber-he/go/util"
)

func TestDisplayVersion(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	util.DisplayVersion(&out, "myapp")

	got := out.String()
	if !strings.HasPrefix(got, "myapp version ") || strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
		t.Errorf("DisplayVersion() = %q, expected one line starting with %q", got, "myapp version ")
	}
}

func TestFormatAge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		timestamp time.Time
		expected  string
	}{
		{
			timestamp: time.Now().Add(-time.Duration(0)),
			expected:  "0s",
		},
		{
			timestamp: time.Now().Add(-time.Hour * 24 * 7 * 3),
			expected:  "3w",
		},
		{
			timestamp: time.Now().Add(-time.Hour * 24 * 7 * 3).Add(-time.Second),
			expected:  "3w1s",
		},
		{
			timestamp: time.Now().Add(-time.Hour * 24 * 7 * 3).Add(-time.Minute),
			expected:  "3w1m",
		},
		{
			timestamp: time.Now().Add(-time.Hour * 24 * 7 * 3).Add(-time.Hour).Add(-time.Minute),
			expected:  "3w1h",
		},
		{
			timestamp: time.Now().Add(-time.Minute * 5),
			expected:  "5m0s",
		},
		{
			timestamp: time.Now().Add(-time.Hour).Add(-time.Second * 30),
			expected:  "1h30s",
		},
		{
			timestamp: time.Now().Add(-time.Hour * 25),
			expected:  "1d1h",
		},
	}

	for _, tt := range tests {
		t.Run("util.FormatAge", func(t *testing.T) {
			t.Parallel()

			if util.FormatAge(tt.timestamp) != tt.expected {
				t.Errorf(
					"FormatAge() failed, expected %s, got %s",
					tt.expected,
					util.FormatAge(tt.timestamp),
				)
			}
		})
	}
}

func TestLastSplitItem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		sep      string
		expected string
	}{
		{
			input:    "foo/bar/baz",
			sep:      "/",
			expected: "baz",
		},
		{
			input:    "foo/bar/baz",
			sep:      "b",
			expected: "az",
		},
		{
			input:    "foo/bar/baz",
			sep:      "z",
			expected: "",
		},
		{
			input:    "foo/bar/baz",
			sep:      "",
			expected: "z",
		},
	}

	for _, tt := range tests {
		t.Run("util.LastSplitItem", func(t *testing.T) {
			t.Parallel()

			if util.LastSplitItem(tt.input, tt.sep) != tt.expected {
				t.Errorf(
					"LastSplitItem() failed, expected %s, got %s",
					tt.expected,
					util.LastSplitItem(tt.input, tt.sep),
				)
			}
		})
	}
}

func TestLineVisualWidth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		str      string
		linePos  int
		expected int
	}{
		{
			str:      "\t",
			linePos:  8,
			expected: 16,
		},
		{
			str:      "foo",
			linePos:  0,
			expected: 3,
		},
		{
			str:      "foo\t",
			linePos:  0,
			expected: 8,
		},
		{
			str:      "foo\tbar",
			linePos:  0,
			expected: 11,
		},
		{
			str:      "foo\tbar\t",
			linePos:  0,
			expected: 16,
		},
		{
			str:      "foo\tbar\tbaz",
			linePos:  0,
			expected: 19,
		},
	}

	for _, tt := range tests {
		t.Run("LineVisualWidth", func(t *testing.T) {
			t.Parallel()

			if util.LineVisualWidth(tt.linePos, tt.str) != tt.expected {
				t.Errorf(
					"LineVisualWidth() failed, expected %d, got %d",
					tt.expected,
					util.LineVisualWidth(tt.linePos, tt.str),
				)
			}
		})
	}
}

func TestRegexValue(t *testing.T) {
	t.Parallel()

	var value util.RegexValue

	if value.Regexp() != nil || value.String() != "" {
		t.Fatal("expected an unset RegexValue to have no regex")
	}

	err := value.Set("[")
	if err == nil {
		t.Fatal("expected an error for an invalid regex")
	}

	err = value.Set("^node-[0-9]+$")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if value.String() != "^node-[0-9]+$" {
		t.Errorf("expected String() %q, got %q", "^node-[0-9]+$", value.String())
	}

	if !value.Regexp().MatchString("node-12") || value.Regexp().MatchString("node-x") {
		t.Error("compiled regex did not match as expected")
	}
}

func TestWrapLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		str      string
		width    int
		expected string
	}{
		{
			str:      "",
			width:    80,
			expected: "",
		},
		{
			str:      "foo bar baz",
			width:    80,
			expected: "foo bar baz",
		},
		{
			str:      "foo bar baz",
			width:    3,
			expected: "foo\nbar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    5,
			expected: "foo\nbar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    6,
			expected: "foo\nbar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    7,
			expected: "foo bar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    8,
			expected: "foo bar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    9,
			expected: "foo bar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    10,
			expected: "foo bar\nbaz",
		},
		{
			str:      "foo bar baz",
			width:    11,
			expected: "foo bar baz",
		},
		{
			str:      "foo bar baz",
			width:    12,
			expected: "foo bar baz",
		},
		{
			str:      "  two leading spaces",
			width:    11,
			expected: "  two\nleading\nspaces",
		},
		{
			str:      "  two leading spaces",
			width:    13,
			expected: "  two leading\nspaces",
		},
	}

	for _, tt := range tests {
		t.Run("util.WrapLine", func(t *testing.T) {
			t.Parallel()

			if util.WrapLine(tt.str, tt.width) != tt.expected {
				t.Errorf(
					"WrapLine() failed, expected %s, got %s",
					tt.expected,
					util.WrapLine(tt.str, tt.width),
				)
			}
		})
	}
}

func TestWrapTextToWidth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		str      string
		width    int
		expected string
	}{
		{
			str:      "",
			width:    80,
			expected: "\n",
		},

		{
			str:      "foo bar baz",
			width:    80,
			expected: "foo bar baz\n",
		},

		{
			str:      "foo bar baz",
			width:    3,
			expected: "foo\nbar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    5,
			expected: "foo\nbar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    6,
			expected: "foo\nbar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    7,
			expected: "foo bar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    8,
			expected: "foo bar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    9,
			expected: "foo bar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    10,
			expected: "foo bar\nbaz\n",
		},
		{
			str:      "foo bar baz",
			width:    11,
			expected: "foo bar baz\n",
		},
		{
			str:      "foo bar baz",
			width:    12,
			expected: "foo bar baz\n",
		},
		// Preserve leading tab.
		{
			str:      "\ttesting 1 2 3",
			width:    80,
			expected: "\ttesting 1 2 3\n",
		},
		// Lines will be joined to a single line.
		{
			str:      "testing\n1 2 3",
			width:    80,
			expected: "testing 1 2 3\n",
		},
		// Two paragraphs, joine to a single line each with a blank line separating the two.
		{
			str:      "testing\n123\n\n2nd\nparagraph",
			width:    80,
			expected: "testing 123\n\n2nd paragraph\n",
		},
	}

	for _, tt := range tests {
		t.Run("util.WrapTextToWidth", func(t *testing.T) {
			t.Parallel()

			if util.WrapTextToWidth(tt.width, tt.str) != tt.expected {
				t.Errorf(
					"WrapTextToWidth() failed, expected [%s], got [%s]",
					tt.expected,
					util.WrapTextToWidth(tt.width, tt.str),
				)
			}
		})
	}
}
