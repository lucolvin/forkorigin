package license

import "strings"

// DiffLine is one line of a rendered license diff. Op is " " (context), "-"
// (removed) or "+" (added).
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// maxDiffLines caps the output so a full license replacement (e.g. MIT -> GPL,
// which is hundreds of changed lines) can't produce an unbounded payload.
const maxDiffLines = 1200

// maxInputLines caps the LCS work (O(n*m)); license files are small, so this is
// only a guard against pathological inputs.
const maxInputLines = 2000

// DiffLines computes a line-level diff from oldText to newText using a longest
// common subsequence. Suitable for small files like license texts.
func DiffLines(oldText, newText string) []DiffLine {
	a := splitLines(oldText)
	b := splitLines(newText)
	if len(a) > maxInputLines {
		a = a[:maxInputLines]
	}
	if len(b) > maxInputLines {
		b = b[:maxInputLines]
	}

	n, m := len(a), len(b)
	// lcs[i][j] = length of LCS of a[i:], b[j:].
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	out := make([]DiffLine, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			out = append(out, DiffLine{Op: " ", Text: a[i]})
			i++
			j++
		} else if lcs[i+1][j] >= lcs[i][j+1] {
			out = append(out, DiffLine{Op: "-", Text: a[i]})
			i++
		} else {
			out = append(out, DiffLine{Op: "+", Text: b[j]})
			j++
		}
		if len(out) >= maxDiffLines {
			return out
		}
	}
	for ; i < n && len(out) < maxDiffLines; i++ {
		out = append(out, DiffLine{Op: "-", Text: a[i]})
	}
	for ; j < m && len(out) < maxDiffLines; j++ {
		out = append(out, DiffLine{Op: "+", Text: b[j]})
	}
	return out
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
