// Package content holds the rules for the question bank: how text is compared for duplicates
// now, and the import and review workflow in later phases.
package content

import (
	"crypto/sha256"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Normalise reduces question text to the form duplicates are compared in: Unicode NFC,
// lower case, with punctuation and runs of white space collapsed to single spaces. Letters
// with diacritics are kept as they are, because in Yoruba, Igbo and Hausa they change meaning.
func Normalise(s string) string {
	s = norm.NFC.String(s)
	var b strings.Builder
	b.Grow(len(s))
	space := true
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(unicode.ToLower(r))
			space = false
		default:
			if !space {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// Hash is the exact-duplicate key for a piece of normalised text.
func Hash(normalised string) []byte {
	sum := sha256.Sum256([]byte(normalised))
	return sum[:]
}
