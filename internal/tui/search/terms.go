package search

import "strings"

// queryTerms returns what a preview highlights of a query: its bare words
// and its quoted phrases, without the qualifiers (key:value, -key:value,
// key:"a b"), which say what to search and are not in the text.
func queryTerms(q string) []string {
	var terms []string
	for i := 0; i < len(q); {
		switch q[i] {
		case ' ', '\t', '\n':
			i++
		case '"':
			end := strings.IndexByte(q[i+1:], '"')
			if end < 0 {
				end = len(q) - i - 1
			}
			terms = appendTerm(terms, q[i+1:i+1+end])
			i += end + 2
		default:
			j := i
			var qualifier bool
			for j < len(q) && q[j] != ' ' && q[j] != '\t' && q[j] != '\n' {
				if q[j] == ':' && j > i {
					qualifier = true
					// A quoted value belongs to the qualifier.
					if j+1 < len(q) && q[j+1] == '"' {
						end := strings.IndexByte(q[j+2:], '"')
						if end < 0 {
							j = len(q)
						} else {
							j += end + 3
						}
						break
					}
				}
				j++
			}
			if !qualifier {
				terms = appendTerm(terms, q[i:j])
			}
			i = j
		}
	}
	return terms
}

func appendTerm(terms []string, t string) []string {
	if t = strings.TrimSpace(t); t == "" {
		return terms
	}
	return append(terms, t)
}
