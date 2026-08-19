package poller

import (
	"context"
	"fmt"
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
	ReappearAfter    time.Duration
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
		p.MaxListingAge = 15 * time.Minute
	}
	if p.MaxAlertsPerTick <= 0 {
		p.MaxAlertsPerTick = 5
	}
	if p.ReappearAfter <= 0 {
		p.ReappearAfter = 3 * time.Hour
	}

	for !p.quietDone {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if p.tick(ctx, true) {
			p.quietDone = true
			p.liveSince = time.Now()
			p.Log.Printf("poller: live mode since %s (max age %s, reappear after %s)",
				p.liveSince.Format(time.RFC3339), p.MaxListingAge, p.ReappearAfter)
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
	priceAlerts, reappearAlerts := 0, 0

	for _, l := range all {
		obs, err := p.Store.ObserveListing(l, p.ReappearAfter)
		if err != nil {
			p.Log.Printf("poller: observe: %v", err)
			continue
		}
		if !obs.IsNew && !obs.PriceChanged && !obs.Reappeared {
			continue
		}

		kind := notify.AlertNew
		oldPrice := obs.OldPrice
		event := fmt.Sprintf("new:%s", l.ExternalID)
		switch {
		case obs.Reappeared:
			kind = notify.AlertReappeared
			event = fmt.Sprintf("reappear:%s", time.Now().UTC().Truncate(time.Minute).Format(time.RFC3339))
		case obs.PriceChanged && !obs.IsNew:
			kind = notify.AlertPriceChange
			event = fmt.Sprintf("price:%.0f", l.PriceUSD)
		case obs.IsNew:
			if !isLive(l, p.liveSince, p.MaxListingAge) {
				skippedOld++
				continue
			}
			event = fmt.Sprintf("new:%s", l.ExternalID)
		}

		enriched := false
		for _, a := range active {
			ok := matcher.Match(l, a.Filter)
			if !ok {
				continue
			}
			if sentThisTick[a.User.ID] >= p.MaxAlertsPerTick {
				skippedCap++
				continue
			}
			need, err := p.Store.NeedsNotifyEvent(a.User.ID, l.Source, l.ExternalID, event)
			if err != nil || !need {
				continue
			}
			if !enriched {
				source.EnrichPhotos(ctx, p.Sources, &l, source.MaxPhotos)
				enriched = true
			}
			if err := notify.SendAlert(p.Bot, a.User.ChatID, l, kind, oldPrice); err != nil {
				p.Log.Printf("poller: notify user %d: %v", a.User.TelegramID, err)
				continue
			}
			if err := p.Store.MarkSentEvent(a.User.ID, l.Source, l.ExternalID, l.PriceUSD, event); err != nil {
				p.Log.Printf("poller: mark sent: %v", err)
			}
			sentThisTick[a.User.ID]++
			notified++
			switch kind {
			case notify.AlertPriceChange:
				priceAlerts++
			case notify.AlertReappeared:
				reappearAlerts++
			}
		}
	}
	if skippedOld > 0 || skippedCap > 0 || notified > 0 {
		p.Log.Printf("poller: notified=%d price=%d reappear=%d skipped_old=%d skipped_cap=%d",
			notified, priceAlerts, reappearAlerts, skippedOld, skippedCap)
	}
	return true
}

func isLive(l model.Listing, liveSince time.Time, maxAge time.Duration) bool {
	// Quiet bootstrap already absorbed the backlog. After that, creation within
	// maxAge is enough — do not require CreatedAt > liveSince (restart race).
	_ = liveSince
	if l.CreatedAt.IsZero() {
		return false
	}
	return time.Since(l.CreatedAt) <= maxAge
}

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
				source.EnrichPhotos(ctx, p.Sources, &l, source.MaxPhotos)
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
