package grabber

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestMangaOniDoesNotClaimNoraNoFansub(t *testing.T) {
	html, err := os.ReadFile("testdata/volumes/noranofansub_series.html")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(html)
	}))
	defer server.Close()

	site := NewPlainHTML(&Grabber{URL: server.URL + "/lector/series/your-royal-highness-is-happy/"})
	if ok, err := site.Test(); !ok || err != nil {
		t.Fatalf("Test() = %v, %v", ok, err)
	}
	if got := site.site.Rows; got != ".list .element" {
		t.Fatalf("matched %q instead of NoraNoFansub's rows", got)
	}
	chapters, errs := site.FetchChapters()
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	found := map[float64]bool{}
	for _, ch := range chapters {
		found[ch.GetNumber()] = true
	}
	if !found[40] || !found[41] {
		t.Fatalf("missing NoraNoFansub chapters 40 and 41, got %v", found)
	}
}
