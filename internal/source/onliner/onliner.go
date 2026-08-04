package onliner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	ID       int64 `json:"id"`
	Price    struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
		Converted struct {
			USD struct {
				Amount string `json:"amount"`
			} `json:"USD"`
		} `json:"converted"`
	} `json:"price"`
	RentType string `json:"rent_type"`
	Location struct {
		Address  string  `json:"address"`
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

func (s *Source) fetchPage(ctx context.Context, q model.Query, page int) ([]model.Listing, int, error) {
	u, _ := url.Parse("https://ak.api.onliner.by/search/apartments")
	vals := u.Query()
	vals.Set("currency", "usd")
	vals.Set("page", strconv.Itoa(page))
	// Minsk bounds
	vals.Set("bounds[lb][lat]", "53.76")
	vals.Set("bounds[lb][long]", "27.31")
	vals.Set("bounds[rt][lat]", "54.09")
	vals.Set("bounds[rt][long]", "27.80")

	rooms := q.Rooms
	if len(rooms) == 0 {
		rooms = []int{1, 2, 3, 4}
	}
	for _, r := range rooms {
		vals.Add("rent_type[]", rentType(r))
	}
	if q.PriceMin > 0 {
		vals.Set("price[min]", strconv.Itoa(q.PriceMin))
	}
	if q.PriceMax > 0 {
		vals.Set("price[max]", strconv.Itoa(q.PriceMax))
	}
	if q.OwnerOnly {
		vals.Set("only_owner", "true")
	}
	for _, m := range q.Metro {
		if line := metroLineParam(m); line != "" {
			vals.Add("metro[]", line)
		}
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
			photos = []string{photo}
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

func metroLineParam(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	switch m {
	case "red", "red_line", "красная", "красная линия":
		return "red_line"
	case "blue", "blue_line", "синяя", "синяя линия":
		return "blue_line"
	case "green", "green_line", "зеленая", "зелёная", "зеленая линия", "зелёная линия":
		return "green_line"
	default:
		// station names are not supported as metro[] on onliner search in the same way;
		// leave empty so wide fetch continues, local matcher handles stations.
		return ""
	}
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
