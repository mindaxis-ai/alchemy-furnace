package orchestration

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type DocumentExcerpt struct {
	Source string `json:"source"`
	Title  string `json:"title"`
	Text   string `json:"text"`
}

func documentTerms(text string) map[string]bool {
	terms := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		letters := []rune(word)
		if len(letters) >= 3 {
			switch word {
			case "the", "and", "please", "what", "how", "this", "with", "about", "skill":
			default:
				terms[word] = true
			}
		}
		for i := 1; i < len(letters); i++ {
			if unicode.Is(unicode.Han, letters[i-1]) && unicode.Is(unicode.Han, letters[i]) {
				terms[string(letters[i-1:i+1])] = true
			}
		}
	}
	return terms
}

// RetrieveDocuments performs bounded lexical retrieval inside one agent's document collection.
func RetrieveDocuments(query string, documents []DocumentExcerpt) []DocumentExcerpt {
	terms := documentTerms(query)
	type candidate struct {
		excerpt DocumentExcerpt
		score   int
	}
	var hits []candidate
	for _, doc := range documents {
		runes := []rune(doc.Text)
		for offset := 0; offset < len(runes); offset += 600 {
			part := string(runes[offset:min(offset+720, len(runes))])
			score := 0
			for term := range documentTerms(doc.Title + "\n" + part) {
				if terms[term] {
					score++
				}
			}
			if score > 0 {
				hits = append(hits, candidate{DocumentExcerpt{Title: doc.Title, Text: part}, score})
			}
		}
	}
	slices.SortStableFunc(hits, func(a, b candidate) int { return b.score - a.score })
	var result []DocumentExcerpt
	for i, hit := range hits[:min(4, len(hits))] {
		hit.excerpt.Source = fmt.Sprintf("D%d", i+1)
		result = append(result, hit.excerpt)
	}
	return result
}
