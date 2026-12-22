package content

import (
	"bytes"
	"testing"
)

func TestNormalise(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"case and punctuation", "  What is 2 + 2?  ", "what is 2 2"},
		{"collapses white space", "A\n\n  B\tC", "a b c"},
		{"keeps Yoruba tone marks", "Ọ̀rọ̀ wo ni?", "ọ̀rọ̀ wo ni"},
		{"keeps Hausa hooked letters", "Ƙasa da Ɗaki", "ƙasa da ɗaki"},
		{"keeps Arabic", "ما معنى كتاب؟", "ما معنى كتاب"},
		{"empty", " ?! ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Normalise(tt.in); got != tt.want {
				t.Fatalf("Normalise(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormaliseTreatsComposedAndDecomposedAlike(t *testing.T) {
	composed := "caf\u00e9"    // é as one code point
	decomposed := "cafe\u0301" // e followed by a combining acute
	if Normalise(composed) != Normalise(decomposed) {
		t.Fatal("the same word in two Unicode forms normalised differently")
	}
	if !bytes.Equal(Hash(Normalise(composed)), Hash(Normalise(decomposed))) {
		t.Fatal("hashes differ")
	}
}

func TestDiacriticsDistinguishWords(t *testing.T) {
	// ọkọ (husband) and oko (farm) are different Yoruba words.
	if Normalise("ọkọ") == Normalise("oko") {
		t.Fatal("diacritics were stripped")
	}
}
