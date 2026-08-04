package store_test

import (
	"path/filepath"
	"testing"

	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/store"
)

func TestUpsertAndFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	u, err := s.UpsertUser(42, 42)
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.GetFilter(u.ID)
	if err != nil || f == nil {
		t.Fatalf("filter: %v %#v", err, f)
	}
	f.PriceMax = 350
	f.Rooms = []int{1, 2}
	if err := s.SaveFilter(*f); err != nil {
		t.Fatal(err)
	}
	f2, _ := s.GetFilter(u.ID)
	if f2.PriceMax != 350 {
		t.Fatalf("got %+v", f2)
	}

	isNew, err := s.MarkSeen(model.SourceOnliner, "1")
	if err != nil || !isNew {
		t.Fatalf("seen1: %v %v", isNew, err)
	}
	isNew, _ = s.MarkSeen(model.SourceOnliner, "1")
	if isNew {
		t.Fatal("expected duplicate")
	}
}
