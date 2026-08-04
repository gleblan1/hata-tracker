package poller

import (
	"context"
	"log"
	"time"

	"github.com/keksk/hata-tracker/internal/matcher"
	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/notify"
	"github.com/keksk/hata-tracker/internal/source"
	"github.com/keksk/hata-tracker/internal/store"
)

type Poller struct {
	Store            *store.Store
	Sources          []source.Source
	Bot              notify.Sender
	Interval         time.Duration
	MaxListingAge    time.Duration
	MaxAlertsPerTick int
	Log              *log.Logger

	quietDone bool
	liveSince time.Time
}

func (p *Poller) Run(ctx context.Context) {
	if p.Log == nil {
		p.Log = log.Default()
	}
	if p.Interval <= 0 {
		p.Interval = 75 * time.Second
	}
	if p.MaxListingAge <= 0 {
		// Live window: only ads created moments ago.
		p.MaxListingAge = 5 * time.Minute
	}
	if p.MaxAlertsPerTick <= 0 {
		p.MaxAlertsPerTick = 5
	}

	// Keep retrying quiet bootstrap until we actually mark something.
	// Otherwise an empty/failed first fetch would later dump the whole backlog.
	for !p.quietDone {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if p.tick(ctx, true) {
			p.quietDone = true
			p.liveSince = time.Now()
			p.Log.Printf("poller: live mode since %s (max age %s)",
				p.liveSince.Format(time.RFC3339), p.MaxListingAge)
			break
		}
		p.Log.Printf("poller: quiet bootstrap incomplete, retry in 15s")
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}

	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.tick(ctx, false)
		}
	}
}

// tick returns true for a successful quiet pass (marked at least one listing).
func (p *Poller) tick(ctx context.Context, quiet bool) bool {
	active, err := p.Store.ListActiveUserFilters()
	if err != nil {
		p.Log.Printf("poller: list users: %v", err)
		return false
	}
	filters := make([]model.Filter, 0, len(active))
	for _, a := range active {
		filters = append(filters, a.Filter)
	}
	q := matcher.AggregateQuery(filters)

	var all []model.Listing
	okSources := 0
	for i, src := range p.Sources {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Duration(800+i*200) * time.Millisecond):
			}
		}
		list, err := src.Fetch(ctx, q)
		if err != nil {
			p.Log.Printf("poller: %s fetch: %v", src.Name(), err)
			continue
		}
		okSources++
		p.Log.Printf("poller: %s got %d listings", src.Name(), len(list))
		all = append(all, list...)
	}

	if quiet || !p.quietDone {
		if len(all) == 0 || okSources == 0 {
			p.Log.Printf("poller: quiet skip (no listings yet)")
			return false
		}
		if err := p.Store.MarkSeenBatch(all); err != nil {
			p.Log.Printf("poller: quiet mark seen: %v", err)
			return false
		}
		p.Log.Printf("poller: quiet first run marked %d listings", len(all))
		return true
	}

	sentThisTick := map[int64]int{}
	notified, skippedOld, skippedCap := 0, 0, 0

	for _, l := range all {
		isNew, err := p.Store.MarkSeen(l.Source, l.ExternalID)
		if err != nil {
			p.Log.Printf("poller: mark seen: %v", err)
			continue
		}
		if !isNew {
			continue
		}
		if !isLive(l, p.liveSince, p.MaxListingAge) {
			skippedOld++
			continue
		}
		for _, a := range active {
			if !matcher.Match(l, a.Filter) {
				continue
			}
			if sentThisTick[a.User.ID] >= p.MaxAlertsPerTick {
				skippedCap++
				continue
			}
			sent, err := p.Store.WasSent(a.User.ID, l.Source, l.ExternalID)
			if err != nil || sent {
				continue
			}
			if err := notify.SendListing(p.Bot, a.User.ChatID, l); err != nil {
				p.Log.Printf("poller: notify user %d: %v", a.User.TelegramID, err)
				continue
			}
			if err := p.Store.MarkSent(a.User.ID, l.Source, l.ExternalID); err != nil {
				p.Log.Printf("poller: mark sent: %v", err)
			}
			sentThisTick[a.User.ID]++
			notified++
		}
	}
	if skippedOld > 0 || skippedCap > 0 || notified > 0 {
		p.Log.Printf("poller: notified=%d skipped_old=%d skipped_cap=%d", notified, skippedOld, skippedCap)
	}
	return true
}

// isLive allows only ads created after monitoring started and within the live window.
func isLive(l model.Listing, liveSince time.Time, maxAge time.Duration) bool {
	if l.CreatedAt.IsZero() {
		return false
	}
	// Small skew so we don't drop ads created in the same second as bootstrap.
	const skew = 30 * time.Second
	if !liveSince.IsZero() && l.CreatedAt.Before(liveSince.Add(-skew)) {
		return false
	}
	return time.Since(l.CreatedAt) <= maxAge
}

// FetchMatching returns up to limit listings matching the filter (for /test).
func (p *Poller) FetchMatching(ctx context.Context, f model.Filter, limit int) ([]model.Listing, error) {
	q := matcher.AggregateQuery([]model.Filter{f})
	var out []model.Listing
	for _, src := range p.Sources {
		if !sourceEnabled(src.Name(), f.Sources) {
			continue
		}
		list, err := src.Fetch(ctx, q)
		if err != nil {
			p.Log.Printf("test fetch %s: %v", src.Name(), err)
			continue
		}
		for _, l := range list {
			if matcher.Match(l, f) {
				out = append(out, l)
				if len(out) >= limit {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func sourceEnabled(name string, sources []string) bool {
	if len(sources) == 0 {
		return true
	}
	for _, s := range sources {
		if s == name {
			return true
		}
	}
	return false
}
