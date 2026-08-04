package poller

import (
	"testing"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
)

func TestIsLive(t *testing.T) {
	liveSince := time.Now().Add(-1 * time.Minute)
	maxAge := 15 * time.Minute

	if isLive(model.Listing{}, liveSince, maxAge) {
		t.Fatal("zero timestamps must not be live")
	}
	// Created just before bot start, but still within maxAge — must pass.
	if !isLive(model.Listing{CreatedAt: liveSince.Add(-2 * time.Minute)}, liveSince, maxAge) {
		t.Fatal("fresh create before liveSince should still be live")
	}
	if isLive(model.Listing{CreatedAt: time.Now().Add(-2 * time.Hour)}, liveSince, maxAge) {
		t.Fatal("old create must not be live")
	}
}
