package onliner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/source"
)

type Source struct {
	client *http.Client
}

func New(client *http.Client) *Source {
	if client == nil {
		client = source.NewHTTPClient()
	}
	return &Source{client: client}
}

func (s *Source) Name() string { return model.SourceOnliner }

type apiResp struct {
	Apartments []apiApt `json:"apartments"`
	Page       struct {
		Current int `json:"current"`
		Last    int `json:"last"`
	} `json:"page"`
}

type apiApt struct {
	ID    int64 `json:"id"`
	Price struct {
		Amount    string `json:"amount"`
		Currency  string `json:"currency"`
		Converted struct {
			USD struct {
				Amount string `json:"amount"`
			} `json:"USD"`
		} `json:"converted"`
	} `json:"price"`
	RentType string `json:"rent_type"`
	Location struct {
		Address     string `json:"address"`
		UserAddress string `json:"user_address"`
	} `json:"location"`
	Photo   string `json:"photo"`
	Contact struct {
		Owner bool `json:"owner"`
	} `json:"contact"`
	CreatedAt  string `json:"created_at"`
	LastTimeUp string `json:"last_time_up"`
	URL        string `json:"url"`
}

func (s *Source) Fetch(ctx context.Context, q model.Query) ([]model.Listing, error) {
	var all []model.Listing
	for page := 1; page <= 3; page++ {
		list, last, err := s.fetchPage(ctx, q, page)
		if err != nil {
			return all, err
		}
		all = append(all, list...)
		if page >= last || len(list) == 0 {
			break
		}
	}
	return all, nil
}

func (s *Source) fetchPage(ctx context.Context, _ model.Query, page int) ([]model.Listing, int, error) {
	u, _ := url.Parse("https://ak.api.onliner.by/search/apartments")
	vals := u.Query()
	vals.Set("currency", "usd")
	vals.Set("page", strconv.Itoa(page))
	vals.Set("order", "created_at:desc")
	// Minsk bounds only — user filters are applied locally.
	vals.Set("bounds[lb][lat]", "53.76")
	vals.Set("bounds[lb][long]", "27.31")
	vals.Set("bounds[rt][lat]", "54.09")
	vals.Set("bounds[rt][long]", "27.80")
	for _, r := range []int{1, 2, 3, 4, 5, 6} {
		vals.Add("rent_type[]", rentType(r))
	}
	u.RawQuery = vals.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", source.DefaultUA)
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("onliner: status %d: %s", resp.StatusCode, truncate(body, 200))
	}

	var parsed apiResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}

	out := make([]model.Listing, 0, len(parsed.Apartments))
	for _, a := range parsed.Apartments {
		price := parseFloat(a.Price.Converted.USD.Amount)
		if price == 0 && strings.EqualFold(a.Price.Currency, "USD") {
			price = parseFloat(a.Price.Amount)
		}
		addr := a.Location.UserAddress
		if addr == "" {
			addr = a.Location.Address
		}
		photo := a.Photo
		var photos []string
		if photo != "" {
			photos = source.LimitPhotos([]string{photo}, source.MaxPhotos)
		}
		created, _ := time.Parse(time.RFC3339, a.CreatedAt)
		up, _ := time.Parse(time.RFC3339, a.LastTimeUp)
		link := a.URL
		if link == "" {
			link = fmt.Sprintf("https://r.onliner.by/ak/apartments/%d", a.ID)
		}
		title := fmt.Sprintf("%s · %s", humanRentType(a.RentType), addr)
		out = append(out, model.Listing{
			Source:     model.SourceOnliner,
			ExternalID: strconv.FormatInt(a.ID, 10),
			URL:        link,
			Title:      title,
			PriceUSD:   price,
			Rooms:      roomsFromRentType(a.RentType),
			Address:    addr,
			Owner:      a.Contact.Owner,
			Photos:     photos,
			RawText:    strings.ToLower(title + " " + addr),
			CreatedAt:  created,
			LastTimeUp: up,
		})
	}
	last := parsed.Page.Last
	if last == 0 {
		last = 1
	}
	return out, last, nil
}

func rentType(rooms int) string {
	switch {
	case rooms <= 0:
		return "room"
	case rooms == 1:
		return "1_room"
	case rooms >= 6:
		return "6_rooms"
	default:
		return fmt.Sprintf("%d_rooms", rooms)
	}
}

func roomsFromRentType(rt string) int {
	switch rt {
	case "room":
		return 0
	case "1_room":
		return 1
	case "2_rooms":
		return 2
	case "3_rooms":
		return 3
	case "4_rooms":
		return 4
	case "5_rooms":
		return 5
	case "6_rooms":
		return 6
	default:
		return 0
	}
}

func humanRentType(rt string) string {
	r := roomsFromRentType(rt)
	if r == 0 {
		return "Комната"
	}
	return fmt.Sprintf("%d-комн.", r)
}

var gallerySlideRe = regexp.MustCompile(`url\((https://imgproxy\.onliner\.by/[^)\s]+)\)[^>]*class="apartment-gallery__slide"`)

// EnrichPhotos loads extra gallery images from the apartment HTML page.
// Search API only returns a single cover photo.
func (s *Source) EnrichPhotos(ctx context.Context, l *model.Listing, limit int) {
	if l == nil || limit <= 1 {
		return
	}
	if len(source.LimitPhotos(l.Photos, limit)) >= limit {
		return
	}
	pageURL := strings.TrimSpace(l.URL)
	if pageURL == "" && l.ExternalID != "" {
		pageURL = fmt.Sprintf("https://r.onliner.by/ak/apartments/%s", l.ExternalID)
	}
	if pageURL == "" {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", source.DefaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Referer", "https://r.onliner.by/ak/")

	resp, err := s.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return
	}
	extra := parseGalleryPhotos(string(body), limit)
	if len(extra) == 0 {
		return
	}
	// Gallery first: the search cover is the same image at a smaller size.
	l.Photos = source.LimitPhotos(append(extra, l.Photos...), limit)
}

func parseGalleryPhotos(html string, limit int) []string {
	matches := gallerySlideRe.FindAllStringSubmatch(html, limit*2)
	urls := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		urls = append(urls, m[1])
	}
	return source.LimitPhotos(urls, limit)
}

func parseFloat(s string) float64 {
	s = strings.ReplaceAll(s, ",", ".")
	s = strings.TrimSpace(s)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}
