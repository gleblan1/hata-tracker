package source

import (
	"reflect"
	"testing"
)

func TestLimitPhotos(t *testing.T) {
	got := LimitPhotos([]string{"", "a", "a", " b ", "c", "d", "e", "f"}, 5)
	want := []string{"a", "b", "c", "d", "e"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if LimitPhotos(nil, 5) != nil && len(LimitPhotos(nil, 5)) != 0 {
		t.Fatal("nil/empty should yield empty")
	}
}

func TestLimitPhotosDropsOnlinerCoverDuplicate(t *testing.T) {
	orig := "aHR0cHM6Ly9jb250/ZW50Lm9ubGluZXIu/YnkvYXBhcnRtZW50/c19waG90by8xL29yaWdpbmFs/L2FiYy5qcGc"
	cover := "https://imgproxy.onliner.by/sig1/w:600/h:400/dpr:2/" + orig
	large := "https://imgproxy.onliner.by/sig2/w:1400/h:930/dpr:2/" + orig
	other := "https://imgproxy.onliner.by/sig3/w:1400/h:930/dpr:2/aHR0cHM6Ly9jb250/ZW50Lm9ubGluZXIu/Ynkvb3RoZXI"
	got := LimitPhotos([]string{large, other, cover}, 5)
	want := []string{large, other}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
