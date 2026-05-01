package app

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"mh/internal/domain"
)

// TestResolveBandNameWithFlag verifies that flag input has precedence.
func TestResolveBandNameWithFlag(t *testing.T) {
	t.Parallel()

	got := resolveBandName("  Caladan Brood  ", []string{"ignored", "value"})
	if got != "Caladan Brood" {
		t.Fatalf("expected trimmed flag value, got %q", got)
	}
}

// TestResolveBandNameWithMultipleArgs verifies that positional words are joined.
func TestResolveBandNameWithMultipleArgs(t *testing.T) {
	t.Parallel()

	got := resolveBandName("", []string{"caladan", "brood"})
	if got != "caladan brood" {
		t.Fatalf("expected joined args, got %q", got)
	}
}

// TestResolveBandNameWithAccents verifies that accented band names are preserved.
func TestResolveBandNameWithAccents(t *testing.T) {
	t.Parallel()

	got := resolveBandName("", []string{"Ágadon"})
	if got != "Ágadon" {
		t.Fatalf("expected accented name preserved, got %q", got)
	}
}

// TestWriteListTableWritesAlignedOutput verifies that list output is rendered as an aligned table.
func TestWriteListTableWritesAlignedOutput(t *testing.T) {
	t.Parallel()

	bands := []domain.FavoriteBand{
		{Name: "Nightwish", ID: "39"},
		{Name: "Opeth", ID: "165"},
	}

	var out bytes.Buffer
	if err := writeListTable(&out, bands); err != nil {
		t.Fatalf("writeListTable returned error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d (%q)", len(lines), out.String())
	}

	assertLineMatches(t, lineAssertion{line: lines[0], pattern: `^band\s+id$`, label: "list header"})
	assertLineMatches(t, lineAssertion{line: lines[1], pattern: `^Nightwish\s+39$`, label: "first list row"})
	assertLineMatches(t, lineAssertion{line: lines[2], pattern: `^Opeth\s+165$`, label: "second list row"})
}

// TestWriteCheckTableWritesAlignedOutput verifies that check output is rendered as an aligned table.
func TestWriteCheckTableWritesAlignedOutput(t *testing.T) {
	t.Parallel()

	rows := []checkRow{
		{
			Band: domain.FavoriteBand{Name: "Black Sabbath", ID: "99"},
			Release: domain.LatestRelease{
				AlbumName: "Paranoid",
				Year:      "1970",
				Type:      "Full-length",
			},
		},
	}

	var out bytes.Buffer
	if err := writeCheckTable(&out, rows); err != nil {
		t.Fatalf("writeCheckTable returned error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d (%q)", len(lines), out.String())
	}

	assertLineMatches(t, lineAssertion{line: lines[0], pattern: `^band\s+nome album\s+anno\s+tipologia$`, label: "check header"})
	assertLineMatches(t, lineAssertion{line: lines[1], pattern: `^Black Sabbath\s+Paranoid\s+1970\s+Full-length$`, label: "check row"})
}

type lineAssertion struct {
	line    string
	pattern string
	label   string
}

// assertLineMatches verifies that one output line matches the expected regex pattern.
func assertLineMatches(t *testing.T, assertion lineAssertion) {
	t.Helper()

	if !regexp.MustCompile(assertion.pattern).MatchString(assertion.line) {
		t.Fatalf("unexpected %s format: %q", assertion.label, assertion.line)
	}
}
