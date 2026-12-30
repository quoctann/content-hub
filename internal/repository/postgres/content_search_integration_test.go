package postgres

import (
	"context"
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/quoctann/content-hub/internal/domain"
)

type searchFixture struct {
	t    *testing.T
	repo domain.ContentRepository
}

func newSearchFixture(t *testing.T) searchFixture {
	t.Helper()
	return searchFixture{t: t, repo: NewContentRepo(newTestPool(t))}
}

func (f searchFixture) add(c domain.Content) int64 {
	f.t.Helper()
	if err := f.repo.Create(context.Background(), &c); err != nil {
		f.t.Fatal(err)
	}
	return c.ID
}

func (f searchFixture) image(ocr, caption string) int64 {
	f.t.Helper()
	return f.add(domain.Content{OCRText: ptr(ocr), Caption: ptr(caption), Link: ptr("https://x/y.png"), Type: domain.Image})
}

func (f searchFixture) search(matchType string, keywords ...string) []int64 {
	f.t.Helper()
	filter := domain.SearchFilter{Keywords: keywords, MatchType: matchType}
	page, err := f.repo.Search(context.Background(), filter, 0, 100)
	if err != nil {
		f.t.Fatalf("Search(%q) error = %v", keywords, err)
	}
	if page.TotalCount != int64(len(page.Items)) {
		f.t.Errorf("Search(%q) total = %d, items = %d", keywords, page.TotalCount, len(page.Items))
	}
	ids := make([]int64, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	return ids
}

func assertIDs(t *testing.T, got []int64, want ...int64) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestSearchMultipleKeywords(t *testing.T) {
	f := newSearchFixture(t)
	both := f.image("bánh mì ngon", "")
	bread := f.image("bánh mì", "")
	tasty := f.image("ngon", "")

	got := f.search("or", "bánh mì", "ngon")
	if len(got) != 3 || got[0] != both || !slices.Contains(got, bread) || !slices.Contains(got, tasty) {
		t.Errorf("or ids = %v, want %d first plus %d and %d", got, both, bread, tasty)
	}
	assertIDs(t, f.search("and", "bánh mì", "ngon"), both)
}

func TestSearchTreatsOperatorsAsText(t *testing.T) {
	f := newSearchFixture(t)
	id := f.image("ngon", "")

	for _, kw := range []string{"a&", "|", "!ngon", "it's", "x:*", `\`, "(", "<->"} {
		if got := f.search("or", "ngon", kw); !slices.Contains(got, id) {
			t.Errorf("Search(ngon, %s) = %v, want %d", kw, got, id)
		}
	}
	assertIDs(t, f.search("or", "!!!"))
	assertIDs(t, f.search("or", "!!!", "&"))
	assertIDs(t, f.search("and", "ngon", "!!!"), id)
}

func TestSearchRanksTitleThenOCRThenCaption(t *testing.T) {
	f := newSearchFixture(t)
	title := f.add(domain.Content{Title: ptr("mèo"), TextData: ptr("x"), Type: domain.Text})
	ocr := f.image("mèo", "")
	text := f.add(domain.Content{Title: ptr("x"), TextData: ptr("mèo"), Type: domain.Text})
	caption := f.image("", "mèo")

	assertIDs(t, f.search("or", "mèo"), title, ocr, text, caption)
}

func TestSearchAccentedKeywordIgnoresEnglishCaption(t *testing.T) {
	f := newSearchFixture(t)
	exact := f.image("mọi thứ vẫn ổn", "")
	misread := f.image("moi thu van on on on", "") // OCR lost the accents
	f.image("", "a cat on on on a table")

	assertIDs(t, f.search("or", "ổn"), exact, misread)
	assertIDs(t, f.search("or", norm.NFD.String("ổn")), exact, misread)
}

func TestSearchMatchesUppercaseOCR(t *testing.T) {
	f := newSearchFixture(t)
	exact := f.image("KHÔNG ĐƯỢC", "")
	accentless := f.image("KHONG DUOC", "")

	assertIDs(t, f.search("or", "không được"), exact, accentless)
}

func TestSearchMixedVietnameseAndEnglish(t *testing.T) {
	f := newSearchFixture(t)
	english := f.image("", "a man eating a sandwich")
	vietnamese := f.image("ăn gì đây", "")
	both := f.image("ăn thôi", "a dog eats food")
	f.image("", "an apple")

	got := f.search("or", "ăn", "eat")
	if len(got) != 3 || got[0] != both || !slices.Contains(got, english) || !slices.Contains(got, vietnamese) {
		t.Errorf("ids = %v, want %d first plus %d and %d", got, both, english, vietnamese)
	}
	assertIDs(t, f.search("and", "ăn", "eat"), both)
}

func TestSearchAccentlessKeyword(t *testing.T) {
	f := newSearchFixture(t)
	work := f.image("đi làm", "")
	cat := f.image("", "a cat sleeping")

	assertIDs(t, f.search("or", "di lam"), work)
	assertIDs(t, f.search("or", "cat"), cat)
	assertIDs(t, f.search("or", "sleep"), cat)
}

func TestSearchAccentlessPrefersLiteralMatch(t *testing.T) {
	f := newSearchFixture(t)
	cut := f.image("cắt cắt cắt", "")
	cat := f.image("", "a cat")
	assertIDs(t, f.search("or", "cat"), cat, cut)

	eat := f.image("ăn", "")
	article := f.image("", "an apple")
	assertIDs(t, f.search("or", "an"), eat, article)
}

// The frontend shows rank as a percentage.
func TestSearchRankStaysWithinOne(t *testing.T) {
	f := newSearchFixture(t)
	f.add(domain.Content{Title: ptr("mèo mèo mèo cat"), OCRText: ptr("mèo cat"), Caption: ptr("cat cat cat cats"), Type: domain.Image})

	for _, keywords := range [][]string{{"mèo"}, {"cat"}, {"mèo", "cat", "meo"}} {
		page, err := f.repo.Search(context.Background(), domain.SearchFilter{Keywords: keywords}, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		if items := page.Items; len(items) != 1 || items[0].Rank <= 0.5 || items[0].Rank > 1 {
			t.Errorf("Search(%q) = %+v, want one row ranked in (0.5, 1]", keywords, items)
		}
	}
}

func TestSearchDoesNotMutateFilter(t *testing.T) {
	f := newSearchFixture(t)
	keywords := []string{" ", "a", "b"}
	f.search("or", keywords...)
	if !slices.Equal(keywords, []string{" ", "a", "b"}) {
		t.Errorf("keywords mutated: %q", keywords)
	}
}

func TestCreateReturnsStoredRow(t *testing.T) {
	repo := NewContentRepo(newTestPool(t))
	c := &domain.Content{Title: ptr("t"), TextData: ptr("x"), Type: domain.Text}
	if err := repo.Create(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 || c.CreatedAt == nil || c.UpdatedAt == nil {
		t.Errorf("Create left fields unset: %+v", c)
	}
}
