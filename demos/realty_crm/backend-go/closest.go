package realtycrm

// alike is how alike two spellings must be to count as one word. At this, Belindur is
// Bellandur and Koramangla is Koramangala, and Whitefield is not Whitehall.
const alike = 0.8

// closest is the one of words most like word, if any is alike enough: Python's
// difflib.get_close_matches(word, words, n=1). Of two just as close it is the one later
// in the alphabet, as in Python.
//
// Speech to text writes the names of places as it hears them, and the agent still means
// the place.
func closest(word string, words []string) (match string, ok bool) {
	b := newPattern(word)
	best := alike
	for _, candidate := range words {
		if s := b.similarity([]rune(candidate)); s > best || s == best && (!ok || candidate > match) {
			best, match, ok = s, candidate, true
		}
	}
	return match, ok
}

// pattern is a word that others are compared with: the second sequence of a
// difflib.SequenceMatcher, which is not symmetric.
type pattern struct {
	text []rune
	// common are the letters that say little about a long text: from 200 letters on, each
	// that is more than one in a hundred of them. No block of equal letters starts there.
	common map[rune]bool
}

func newPattern(word string) pattern {
	p := pattern{text: []rune(word)}
	if n := len(p.text); n >= 200 {
		count := map[rune]int{}
		for _, r := range p.text {
			count[r]++
		}
		p.common = map[rune]bool{}
		for r, times := range count {
			p.common[r] = times > n/100+1
		}
	}
	return p
}

// similarity is SequenceMatcher.ratio(): the letters in equal blocks, over all letters. 1 is
// the same text.
func (p pattern) similarity(a []rune) float64 {
	total := float64(len(a) + len(p.text))
	if total == 0 {
		return 1
	}
	if most := 2 * float64(min(len(a), len(p.text))) / total; most < alike {
		return most // too different in length to look further
	}
	return 2 * float64(p.equal(a, 0, len(p.text))) / total
}

// equal counts the letters in blocks that a and text[from:to] share: the longest block, and
// then the same to its left and to its right.
func (p pattern) equal(a []rune, from, to int) int {
	i, j, size := p.longestBlock(a, from, to)
	if size == 0 {
		return 0
	}
	return size + p.equal(a[:i], from, j) + p.equal(a[i+size:], j+size, to)
}

// longestBlock finds the longest run of letters that is in a, at i, and in text[from:to],
// at j. Of several it takes the first in a, and of those the first in text.
func (p pattern) longestBlock(a []rune, from, to int) (i, j, size int) {
	j = from
	// ending[k] is how long the run is that ends with the letter before text[k].
	ending, next := make([]int, to+1), make([]int, to+1)
	for at, r := range a {
		for k := from; k < to; k++ {
			next[k+1] = 0
			if p.text[k] == r && !p.common[r] {
				next[k+1] = ending[k] + 1
				if run := next[k+1]; run > size {
					i, j, size = at-run+1, k-run+1, run
				}
			}
		}
		ending, next = next, ending
	}
	// The block goes on into common letters.
	for i > 0 && j > from && a[i-1] == p.text[j-1] {
		i, j, size = i-1, j-1, size+1
	}
	for i+size < len(a) && j+size < to && a[i+size] == p.text[j+size] {
		size++
	}
	return i, j, size
}
