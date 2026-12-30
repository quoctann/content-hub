package postgres

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// searchQuery is the full-text part of a search, ready to embed in SQL.
// Its placeholders start at $1 and line up with args.
type searchQuery struct {
	condition string
	rank      string
	args      []any
}

// buildSearchQuery matches each keyword on its own and ranks a row by the sum
// of its keyword scores, so rows covering several keywords come first. The sum
// is divided by the keyword count to stay within 0..1, because the frontend
// shows rank as a percentage. Keywords
// only ever reach Postgres as plainto_tsquery parameters, so user input cannot
// form tsquery operators. ok is false when there is nothing to search for.
func buildSearchQuery(keywords []string, matchType string) (q searchQuery, ok bool) {
	var conditions, ranks []string
	blank := true

	for _, keyword := range keywords {
		keyword = norm.NFC.String(strings.TrimSpace(keyword))
		if keyword == "" {
			continue
		}
		blank = false
		if !strings.ContainsFunc(keyword, isWordRune) {
			continue // punctuation only: has no lexemes to match
		}

		q.args = append(q.args, keyword)
		match := accentlessMatch
		if hasAccent(keyword) {
			match = accentedMatch
		}
		condition, rank := match(fmt.Sprintf("$%d::text", len(q.args)))
		conditions = append(conditions, condition)
		ranks = append(ranks, rank)
	}

	if blank {
		return searchQuery{}, false
	}
	if len(conditions) == 0 {
		return searchQuery{condition: "FALSE", rank: "0.0"}, true
	}

	operator := " OR "
	if matchType == "and" {
		operator = " AND "
	}
	q.condition = "(" + strings.Join(conditions, operator) + ")"
	q.rank = fmt.Sprintf("(%s) / %d", strings.Join(ranks, " + "), len(ranks))
	return q, true
}

// Each keyword scores 0.5..1 for a literal match and below 0.1 for a match that
// only holds once accents are stripped.
const keywordRank = "CASE WHEN %s THEN 0.5 + 0.5 * ts_rank(%s) WHEN %s THEN 0.1 * ts_rank(%s) ELSE 0 END"

// accentedMatch handles keywords that are certainly Vietnamese. The stripped
// fallback finds misread OCR but skips captions (weight D), where "ổn" would
// match the English "on".
func accentedMatch(param string) (condition, rank string) {
	literalQuery := fmt.Sprintf("plainto_tsquery('simple', %s)", param)
	strippedQuery := fmt.Sprintf("plainto_tsquery('simple', public.unaccent(%s))", param)

	literal := "c.search_vector_accent @@ " + literalQuery
	stripped := fmt.Sprintf("(c.search_vector @@ %[1]s AND ts_filter(c.search_vector, '{a,b,c}') @@ %[1]s)", strippedQuery)

	condition = fmt.Sprintf("(%s OR %s)", literal, stripped)
	rank = fmt.Sprintf(keywordRank,
		literal, "c.search_vector_accent, "+literalQuery,
		stripped, "c.search_vector, "+strippedQuery,
	)
	return condition, rank
}

// accentlessMatch handles keywords that may be English or Vietnamese typed
// without accents, so it searches every field. A literal match puts "cat" above
// "cắt", except for English stop words: "an" is more likely to mean "ăn".
// Literal matches weigh captions like OCR text, since most images carry English
// only in their caption.
func accentlessMatch(param string) (condition, rank string) {
	const captionAsOCR = "'{0.4, 0.2, 0.4, 1.0}'" // weights for D, C, B, A
	english := fmt.Sprintf("plainto_tsquery('english', %s)", param)
	query := fmt.Sprintf("(plainto_tsquery('simple', %s) || %s)", param, english)

	literal := fmt.Sprintf("numnode(%s) > 0 AND c.search_vector_accent @@ %s", english, query)
	condition = "c.search_vector @@ " + query
	rank = fmt.Sprintf(keywordRank,
		literal, captionAsOCR+", c.search_vector_accent, "+query,
		condition, "c.search_vector, "+query,
	)
	return condition, rank
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// hasAccent reports whether an NFC string has letters outside ASCII, such as ổ or đ.
func hasAccent(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII && unicode.IsLetter(r) })
}
