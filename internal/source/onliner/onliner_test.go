package onliner

import (
	"strings"
	"testing"
)

func TestParseGalleryPhotos(t *testing.T) {
	html := `
<div class="fotorama">
  <div style="background-image: url(https://imgproxy.onliner.by/aaa/w:1400/h:930/dpr:2/one)"
       data-thumb="https://imgproxy.onliner.by/thumb1" class="apartment-gallery__slide">&nbsp;</div>
  <div style="background-image: url(https://imgproxy.onliner.by/bbb/w:1400/h:930/dpr:2/two)"
       data-thumb="https://imgproxy.onliner.by/thumb2" class="apartment-gallery__slide">&nbsp;</div>
  <div style="background-image: url(https://imgproxy.onliner.by/ccc/w:1400/h:930/dpr:2/three)"
       data-thumb="https://imgproxy.onliner.by/thumb3" class="apartment-gallery__slide">&nbsp;</div>
</div>`
	got := parseGalleryPhotos(html, 5)
	if len(got) != 3 {
		t.Fatalf("got %d photos: %v", len(got), got)
	}
	if !strings.Contains(got[0], "/one") || !strings.Contains(got[1], "/two") {
		t.Fatalf("unexpected urls: %v", got)
	}
}
