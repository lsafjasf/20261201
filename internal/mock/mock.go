// Package mock provides a deterministic local stand-in for an LLM/embedding
// service. It uses hashed bag-of-ngram vectors so tests and demos are
// reproducible without any network access.
package mock

import (
	"errors"
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// FailMarker in a question text makes the mock model return an error.
// It exists so the "import must not corrupt state on failure" path can be
// exercised from the UI and from tests.
const FailMarker = "__FAIL__"

const dim = 512

// ErrModel is returned when the mock model "fails".
var ErrModel = errors.New("mock model: simulated backend failure")

// Model is a stateless deterministic mock of an embedding/classification model.
type Model struct{}

// New returns a ready-to-use mock model.
func New() *Model { return &Model{} }

// isCJK reports whether r is a CJK ideograph or kana/hangul syllable.
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

// Tokenize splits text into lowercase latin/digit words and CJK bigrams.
func Tokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var word []rune
	var cjkRun []rune

	flushWord := func() {
		if len(word) > 0 {
			tokens = append(tokens, string(word))
			word = word[:0]
		}
	}
	flushCJK := func() {
		for _, r := range cjkRun {
			tokens = append(tokens, string(r))
		}
		for i := 0; i+1 < len(cjkRun); i++ {
			tokens = append(tokens, string(cjkRun[i:i+2]))
		}
		cjkRun = cjkRun[:0]
	}

	for _, r := range text {
		switch {
		case isCJK(r):
			flushWord()
			cjkRun = append(cjkRun, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word = append(word, r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return tokens
}

// Embed maps text to a normalized signed hashing vector.
func (m *Model) Embed(text string) ([]float64, error) {
	if strings.Contains(text, FailMarker) {
		return nil, ErrModel
	}
	vec := make([]float64, dim)
	for _, tok := range Tokenize(text) {
		if stopwords[tok] {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(tok))
		sum := h.Sum64()
		idx := sum % dim
		if sum&(1<<63) == 0 {
			vec[idx]++
		} else {
			vec[idx]--
		}
	}
	return normalize(vec), nil
}

func normalize(vec []float64) []float64 {
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return vec
	}
	for i := range vec {
		vec[i] /= norm
	}
	return vec
}

// Cosine returns the cosine similarity of two vectors.
func Cosine(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}

// Centroid averages embedding vectors and normalizes the result.
func Centroid(vecs [][]float64) []float64 {
	if len(vecs) == 0 {
		return nil
	}
	out := make([]float64, dim)
	for _, v := range vecs {
		for i := range out {
			out[i] += v[i]
		}
	}
	return normalize(out)
}
