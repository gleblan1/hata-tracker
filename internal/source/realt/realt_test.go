package realt

import "testing"

func TestParseImagesMany(t *testing.T) {
	raw := []byte(`["https://cdn.realt.by/1","https://cdn.realt.by/2","https://cdn.realt.by/3","https://cdn.realt.by/4","https://cdn.realt.by/5","https://cdn.realt.by/6"]`)
	got := parseImages(raw)
	if len(got) != 5 {
		t.Fatalf("got %d photos: %v", len(got), got)
	}
	if got[0] != "https://cdn.realt.by/1" || got[4] != "https://cdn.realt.by/5" {
		t.Fatalf("unexpected urls: %v", got)
	}
}
