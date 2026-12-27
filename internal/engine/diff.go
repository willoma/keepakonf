package engine

import (
	"strings"

	"github.com/aymanbagabas/go-udiff"
)

// unifiedDiff renders a minimal unified diff (3 lines of context) from
// live to expected — empty when the texts are equal.
func unifiedDiff(live, expected string) []string {
	diff := udiff.Unified("live", "expected", live, expected)
	if diff == "" {
		return nil
	}

	return strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
}
