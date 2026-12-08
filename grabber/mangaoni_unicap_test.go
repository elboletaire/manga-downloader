package grabber

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestMangaOniUnicapImages(t *testing.T) {
	raw := base64.StdEncoding.EncodeToString([]byte(`https://oni.example/manga/261/||["001.jpg","002.webp"]||262`))
	html := `<script>var unicap = '` + raw + `';</script>`
	want := []string{
		"https://oni.example/manga/261/001.jpg",
		"https://oni.example/manga/261/002.webp",
	}
	if got := mangaOniUnicapImages(html); !reflect.DeepEqual(got, want) {
		t.Fatalf("mangaOniUnicapImages() = %#v, want %#v", got, want)
	}
	if got := mangaOniUnicapImages(`<html></html>`); got != nil {
		t.Fatalf("mangaOniUnicapImages() = %#v, want nil", got)
	}
}
