package search

import "strings"

// queryTerms returns what a preview highlights of a query: its bare words
// and its quoted phrases, without the qualifiers (key:value, -key:value,
// key:"a b"), which say what to search and are not in the text. Any token
// with a colon after its first character counts as a qualifier, so 12:30
// and http://x are dropped too. Negated words and the keywords OR, AND and
// NOT are not text either.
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
			terms = appendTerm(terms, q[i+1:i+1+end], false)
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
				terms = appendTerm(terms, q[i:j], true)
			}
			i = j
		}
	}
	return terms
}

// appendTerm adds t to terms unless it is empty. A bare word loses the
// punctuation around it, which the text will not have in the same place,
// and is dropped if it is negated or a boolean keyword.
func appendTerm(terms []string, t string, bare bool) []string {
	t = strings.TrimSpace(t)
	if bare {
		if strings.HasPrefix(t, "-") || t == "OR" || t == "AND" || t == "NOT" {
			return terms
		}
		t = strings.Trim(t, ",.;!?()[]{}'")
	}
	if t == "" {
		return terms
	}
	return append(terms, t)
}
