// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// scaninmortalSeriesHTML is a trimmed copy of a series page: it lists only its
// newest rows, and the toggle loads the rest over ajax (tcb reads those)
const scaninmortalSeriesHTML = `<html><body><h1>Kunlun vive un dragón</h1>
<ul class="wp-manga-chapter-list">
<li class="wp-manga-chapter  scanim-chapter-id-20380 free-chap  "><a href="https://scan-inmortal.com/mg/en-kunlun-vive-un-dragon/capitulo-24/">capitulo 24</a></li>
<li class="wp-manga-chapter  scanim-chapter-id-20323 free-chap  "><a href="https://scan-inmortal.com/mg/en-kunlun-vive-un-dragon/capitulo-23/">capitulo 23</a></li>
</ul>
<button type="button" class="scanim-series-chapter-toggle" aria-expanded="false">Ver todo</button>
</body></html>`

// scaninmortalAjaxRowsHTML is a trimmed copy of the ajax answer: chapter 25 is
// paid (premium-block, its link is "#"), chapter 24 is free
const scaninmortalAjaxRowsHTML = `<ul>
<li class="wp-manga-chapter  scanim-chapter-id-20400 premium coin-10 data-chapter-20400 premium-block  ">
<span class="coin"><i class="fas fa-coins"></i>10</span>
<a href="#">capitulo 25 <i class="fas fa-lock"></i></a></li>
<li class="wp-manga-chapter  scanim-chapter-id-20380 free-chap  ">
<span class="coin free">Free</span>
<a href="https://scan-inmortal.com/mg/en-kunlun-vive-un-dragon/capitulo-24/">capitulo 24</a></li>
</ul>`

// TestScaninmortalToggleDeclined keeps PlainHTML off the series page with the
// toggle, so tcb reads the full list instead of the six rows shown
func TestScaninmortalToggleDeclined(t *testing.T) {
	for _, c := range []struct {
		name string
		html string
		want bool
	}{
		{"the toggle declines the page", scaninmortalSeriesHTML, false},
		{"without the toggle a page is claimed", strings.Replace(scaninmortalSeriesHTML, `<button type="button" class="scanim-series-chapter-toggle" aria-expanded="false">Ver todo</button>`, "", 1), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, c.html)
			}))
			defer srv.Close()

			m := NewPlainHTML(&Grabber{URL: srv.URL + "/mg/en-kunlun-vive-un-dragon/", Settings: &Settings{}})
			got, err := m.Test()
			if err != nil {
				t.Fatalf("Test() error = %v", err)
			}
			if got != c.want {
				t.Errorf("Test() = %v, want %v", got, c.want)
			}
		})
	}
}

// TestScaninmortalPremiumRowLocked locks the paid row of scan-inmortal.com and
// leaves the free ones open. The coin plugin's markup locks it on any host.
func TestScaninmortalPremiumRowLocked(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(scaninmortalAjaxRowsHTML))
	if err != nil {
		t.Fatal(err)
	}
	tcb := Tcb{Grabber: &Grabber{URL: "https://scan-inmortal.com/mg/en-kunlun-vive-un-dragon/"}, chaps: doc.Find("li.wp-manga-chapter")}
	chapters, errs := tcb.FetchChapters()
	if len(errs) != 0 || len(chapters) != 2 {
		t.Fatalf("FetchChapters() = %d chapters, errs %v", len(chapters), errs)
	}
	if !LockedOf(chapters[0]) || LockedOf(chapters[1]) {
		t.Errorf("locked = [%v %v], want [true false]", LockedOf(chapters[0]), LockedOf(chapters[1]))
	}

	tcb.URL = "https://example.com/mg/en-kunlun-vive-un-dragon/"
	chapters, _ = tcb.FetchChapters()
	if !LockedOf(chapters[0]) || LockedOf(chapters[1]) {
		t.Error("the premium row was not locked by its markup on another host")
	}
}

// TestTcbPremiumRowByMarkup checks the coin plugin's rows: a premium-block row
// with a "#" link is locked, and one with a real link (free now) is not.
func TestTcbPremiumRowByMarkup(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<ul>
<li class="wp-manga-chapter premium coin-50 data-chapter-8980 premium-block"><a href="#">Chapter 10.2 <i class="fas fa-lock"></i></a></li>
<li class="wp-manga-chapter premium coin-50 data-chapter-8979 premium-block"><a href="https://example.com/manga/x/chapter-10-1/">Chapter 10.1</a></li>
<li class="wp-manga-chapter free-chap"><a href="https://example.com/manga/x/chapter-9-2/">Chapter 9.2</a></li></ul>`))
	if err != nil {
		t.Fatal(err)
	}
	tcb := Tcb{Grabber: &Grabber{URL: "https://example.com/manga/x/"}, series: "https://example.com/manga/x/", chaps: doc.Find("li.wp-manga-chapter")}
	chapters, errs := tcb.FetchChapters()
	if len(errs) != 0 || len(chapters) != 3 {
		t.Fatalf("FetchChapters() = %d chapters, errs %v", len(chapters), errs)
	}
	if !LockedOf(chapters[0]) || LockedOf(chapters[1]) || LockedOf(chapters[2]) {
		t.Errorf("locked = [%v %v %v], want [true false false]", LockedOf(chapters[0]), LockedOf(chapters[1]), LockedOf(chapters[2]))
	}
}
