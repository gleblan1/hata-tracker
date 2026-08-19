package kufar

import "testing"

func TestKufarPhotosLimit(t *testing.T) {
	images := []apiImage{
		{Path: "a.jpg"},
		{Path: "a.jpg"},
		{Path: "b.jpg"},
		{Path: "c.jpg"},
		{Path: "d.jpg"},
		{Path: "e.jpg"},
		{Path: "f.jpg"},
	}
	got := kufarPhotos(images)
	if len(got) != 5 {
		t.Fatalf("got %d photos: %v", len(got), got)
	}
	if got[0] != "https://rms.kufar.by/v1/gallery/a.jpg" {
		t.Fatalf("unexpected first url %s", got[0])
	}
}
