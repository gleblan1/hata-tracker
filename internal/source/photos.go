package source

import (
	"context"
	"strings"

	"github.com/keksk/hata-tracker/internal/model"
)

// MaxPhotos is how many listing images we keep and send in a Telegram album.
const MaxPhotos = 5

// LimitPhotos returns up to n unique non-empty URLs, preserving order.
func LimitPhotos(urls []string, n int) []string {
	if n <= 0 {
		return nil
	}
	seen := make(map[string]struct{}, n)
	out := make([]string, 0, n)
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		key := photoIdentity(u)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, u)
		if len(out) >= n {
			break
		}
	}
	return out
}

// photoIdentity treats resized Onliner imgproxy URLs of the same original as one photo.
func photoIdentity(u string) string {
	for _, prefix := range []string{"aHR0cHM", "aHR0cDov"} { // base64 of "https" / "http"
		if i := strings.Index(u, prefix); i >= 0 {
			return u[i:]
		}
	}
	if q := strings.IndexByte(u, '?'); q >= 0 {
		u = u[:q]
	}
	return strings.ToLower(u)
}

// PhotoEnricher can fill in extra gallery URLs when the search payload has only a cover.
type PhotoEnricher interface {
	EnrichPhotos(ctx context.Context, l *model.Listing, limit int)
}

// EnrichPhotos asks the matching source for more gallery images when we have fewer than limit.
func EnrichPhotos(ctx context.Context, sources []Source, l *model.Listing, limit int) {
	if l == nil {
		return
	}
	if limit <= 0 {
		limit = MaxPhotos
	}
	l.Photos = LimitPhotos(l.Photos, limit)
	if len(l.Photos) >= limit {
		return
	}
	for _, s := range sources {
		if s.Name() != l.Source {
			continue
		}
		e, ok := s.(PhotoEnricher)
		if !ok {
			return
		}
		e.EnrichPhotos(ctx, l, limit)
		l.Photos = LimitPhotos(l.Photos, limit)
		return
	}
}
