package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/store"

	_ "modernc.org/sqlite"
)

func TestObservePriceAndReappear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	l := model.Listing{Source: model.SourceOnliner, ExternalID: "1", PriceUSD: 400}
	obs, err := s.ObserveListing(l, time.Hour)
	if err != nil || !obs.IsNew {
		t.Fatalf("new: %+v %v", obs, err)
	}
	obs, err = s.ObserveListing(l, time.Hour)
	if err != nil || obs.IsNew || obs.PriceChanged || obs.Reappeared {
		t.Fatalf("same: %+v %v", obs, err)
	}
	l.PriceUSD = 350
	obs, err = s.ObserveListing(l, time.Hour)
	if err != nil || !obs.PriceChanged || obs.OldPrice != 400 {
		t.Fatalf("change: %+v %v", obs, err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	old := time.Now().UTC().Add(-4 * time.Hour).Format(time.RFC3339)
	if _, err := db.Exec(`UPDATE seen_listings SET last_seen_at = ? WHERE external_id = '1'`, old); err != nil {
		t.Fatal(err)
	}
	obs, err = s.ObserveListing(l, 3*time.Hour)
	if err != nil || !obs.Reappeared {
		t.Fatalf("reappear: %+v %v", obs, err)
	}

	u, _ := s.UpsertUser(7, 7)
	_ = s.MarkSentEvent(u.ID, l.Source, l.ExternalID, 350, "price:350")
	need, _ := s.NeedsNotifyEvent(u.ID, l.Source, l.ExternalID, "price:350")
	if need {
		t.Fatal("should not re-notify same event")
	}
	need, _ = s.NeedsNotifyEvent(u.ID, l.Source, l.ExternalID, "reappear:x")
	if !need {
		t.Fatal("should notify reappear event")
	}
}
