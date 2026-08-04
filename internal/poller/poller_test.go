package poller

import (
	"testing"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
)

func TestIsLive(t *testing.T) {
	liveSince := time.Now().Add(-1 * time.Minute)
	maxAge := 5 * time.Minute

	if isLive(model.Listing{}, liveSince, maxAge) {
		t.Fatal("zero CreatedAt must not be live")
	}
	if isLive(model.Listing{CreatedAt: liveSince.Add(-10 * time.Minute)}, liveSince, maxAge) {
		t.Fatal("created before liveSince must not alert")
	}
	if !isLive(model.Listing{CreatedAt: time.Now().Add(-30 * time.Second)}, liveSince, maxAge) {
		t.Fatal("just-created ad should be live")
	}
	if isLive(model.Listing{CreatedAt: time.Now().Add(-20 * time.Minute)}, time.Now().Add(-time.Hour), maxAge) {
		t.Fatal("too old even if after an earlier liveSince")
	}
}
