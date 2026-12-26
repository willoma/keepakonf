package engine

import (
	"fmt"
	"slices"
	"strings"
)

type (
	// diffLine is one line token: its text and whether it ended with a
	// newline.
	diffLine struct {
		text    string
		newline bool
	}

	// diffOp is one step of an edit script.
	diffOp int

	// hunkRange is a half-open range of ops rendered as one hunk.
	hunkRange struct {
		start int
		end   int
	}
)

const (
	opEqual diffOp = iota
	opDelete
	opInsert
)

// unifiedDiff renders a minimal unified diff (3 lines of context) from
// live to expected — empty when the texts are equal.
func unifiedDiff(live, expected string) []string {
	liveLines := splitLines(live)
	expectedLines := splitLines(expected)

	ops := editScript(liveLines, expectedLines)
	hunks := diffHunks(ops)

	if len(hunks) == 0 {
		return nil
	}

	lines := []string{"--- live", "+++ expected"}
	for _, hunk := range hunks {
		lines = append(lines, hunkLines(liveLines, expectedLines, ops, hunk)...)
	}

	return lines
}

// splitLines splits text into line tokens, keeping whether each ended
// with a newline so newline-only changes diff as changed lines.
func splitLines(text string) []diffLine {
	var lines []diffLine

	for text != "" {
		line, rest, newline := strings.Cut(text, "\n")
		lines = append(lines, diffLine{text: line, newline: newline})
		text = rest
	}

	return lines
}

// lcsTable computes the longest-common-subsequence lengths: lengths[i][j]
// is the LCS length of liveLines[i:] and expectedLines[j:].
func lcsTable(liveLines, expectedLines []diffLine) [][]int {
	lengths := make([][]int, len(liveLines)+1)
	for i := range lengths {
		lengths[i] = make([]int, len(expectedLines)+1)
	}

	for liveIndex := range slices.Backward(liveLines) {
		for expectedIndex := range slices.Backward(expectedLines) {
			if liveLines[liveIndex] == expectedLines[expectedIndex] {
				lengths[liveIndex][expectedIndex] = lengths[liveIndex+1][expectedIndex+1] + 1
			} else {
				lengths[liveIndex][expectedIndex] = max(
					lengths[liveIndex+1][expectedIndex],
					lengths[liveIndex][expectedIndex+1],
				)
			}
		}
	}

	return lengths
}

// editScript walks the LCS table into line ops from liveLines to
// expectedLines.
func editScript(liveLines, expectedLines []diffLine) []diffOp {
	lengths := lcsTable(liveLines, expectedLines)
	ops := make([]diffOp, 0, len(liveLines)+len(expectedLines))

	liveIndex, expectedIndex := 0, 0
	for liveIndex < len(liveLines) && expectedIndex < len(expectedLines) {
		switch {
		case liveLines[liveIndex] == expectedLines[expectedIndex]:
			ops = append(ops, opEqual)
			liveIndex++
			expectedIndex++
		case lengths[liveIndex+1][expectedIndex] >= lengths[liveIndex][expectedIndex+1]:
			ops = append(ops, opDelete)
			liveIndex++
		default:
			ops = append(ops, opInsert)
			expectedIndex++
		}
	}

	for ; liveIndex < len(liveLines); liveIndex++ {
		ops = append(ops, opDelete)
	}

	for ; expectedIndex < len(expectedLines); expectedIndex++ {
		ops = append(ops, opInsert)
	}

	return ops
}

// diffHunks groups change ops with up to 3 lines of surrounding
// context, merging hunks whose context touches.
func diffHunks(ops []diffOp) []hunkRange {
	const contextLines = 3

	var hunks []hunkRange

	for index, op := range ops {
		if op == opEqual {
			continue
		}

		last := len(hunks) - 1
		if last >= 0 && index <= hunks[last].end+contextLines {
			hunks[last].end = min(index+1+contextLines, len(ops))

			continue
		}

		hunks = append(hunks, hunkRange{
			start: max(index-contextLines, 0),
			end:   min(index+1+contextLines, len(ops)),
		})
	}

	return hunks
}

// hunkLines renders one hunk: its `@@` header and its prefixed lines.
func hunkLines(liveLines, expectedLines []diffLine, ops []diffOp, hunk hunkRange) []string {
	consumedLive, consumedExpected := lineCounts(ops[:hunk.start])
	countLive, countExpected := lineCounts(ops[hunk.start:hunk.end])

	startLive := consumedLive
	if countLive > 0 {
		startLive++
	}

	startExpected := consumedExpected
	if countExpected > 0 {
		startExpected++
	}

	lines := []string{fmt.Sprintf("@@ -%d,%d +%d,%d @@",
		startLive, countLive, startExpected, countExpected)}

	liveIndex, expectedIndex := consumedLive, consumedExpected
	for _, op := range ops[hunk.start:hunk.end] {
		switch op {
		case opEqual:
			lines = append(lines, prefixedLine(" ", liveLines[liveIndex])...)
			liveIndex++
			expectedIndex++
		case opDelete:
			lines = append(lines, prefixedLine("-", liveLines[liveIndex])...)
			liveIndex++
		case opInsert:
			lines = append(lines, prefixedLine("+", expectedLines[expectedIndex])...)
			expectedIndex++
		}
	}

	return lines
}

// prefixedLine renders one diff line with its prefix, followed by the
// no-newline marker when the token didn't end with a newline.
func prefixedLine(prefix string, line diffLine) []string {
	if line.newline {
		return []string{prefix + line.text}
	}

	return []string{prefix + line.text, `\ No newline at end of file`}
}

// lineCounts counts how many lines a run of ops consumes from each side.
func lineCounts(ops []diffOp) (live, expected int) {
	for _, op := range ops {
		switch op {
		case opEqual:
			live++
			expected++
		case opDelete:
			live++
		case opInsert:
			expected++
		}
	}

	return live, expected
}
