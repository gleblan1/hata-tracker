package kufar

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

func (s *Source) Name() string { return model.SourceKufar }

type apiResp struct {
	Ads        []apiAd `json:"ads"`
	Pagination struct {
		Pages []struct {
			Label  interface{} `json:"label"`
			Num    int         `json:"num"`
			Token  string      `json:"token"`
		} `json:"pages"`
	} `json:"pagination"`
}

type apiAd struct {
	AdID              int64      `json:"ad_id"`
	Subject           string     `json:"subject"`
	AdLink            string     `json:"ad_link"`
	ListID            int64      `json:"list_id"`
	PriceByn          string     `json:"price_byn"`
	PriceUSD          string     `json:"price_usd"`
	Currency          string     `json:"currency"`
	Images            []apiImage `json:"images"`
	AdParameters      []apiParam `json:"ad_parameters"`
	AccountParameters []apiParam `json:"account_parameters"`
	AccountID         interface{} `json:"account_id"`
	CompanyAd         bool       `json:"company_ad"`
	ListTime          string     `json:"list_time"`
	BodyShort         string     `json:"body_short"`
	Calculator        []struct {
		Currency string `json:"currency"`
		Price    string `json:"price"`
	} `json:"calculator"`
}

type apiImage struct {
	Path string `json:"path"`
	ID   string `json:"id"`
}

type apiParam struct {
	P     string      `json:"p"`
	PU    string      `json:"pu"`
	V     interface{} `json:"v"`
	VL    interface{} `json:"vl"`
	Value interface{} `json:"value"`
}

func (s *Source) Fetch(ctx context.Context, q model.Query) ([]model.Listing, error) {
	var all []model.Listing
	cursor := ""
	for page := 0; page < 3; page++ {
		list, next, err := s.fetchPage(ctx, q, cursor)
		if err != nil {
			return all, err
		}
		all = append(all, list...)
		if next == "" || len(list) == 0 {
			break
		}
		cursor = next
	}
	return all, nil
}

func (s *Source) fetchPage(ctx context.Context, q model.Query, cursor string) ([]model.Listing, string, error) {
	u, _ := url.Parse("https://api.kufar.by/search-api/v2/search/rendered-paginated")
	vals := u.Query()
	vals.Set("cat", "1010")
	vals.Set("typ", "let")
	vals.Set("rgn", "7")
	vals.Set("gtsy", "country-belarus~province-minsk~locality-minsk")
	vals.Set("cur", "USD")
	vals.Set("lang", "ru")
	vals.Set("sort", "lst.d")
	vals.Set("size", "30")

	priceMin := q.PriceMin
	priceMax := q.PriceMax
	if priceMax <= 0 {
		priceMax = 5000
	}
	vals.Set("prc", fmt.Sprintf("r:%d,%d", priceMin, priceMax))

	rooms := q.Rooms
	if len(rooms) > 0 {
		parts := make([]string, len(rooms))
		for i, r := range rooms {
			parts[i] = strconv.Itoa(r)
		}
		vals.Set("rms", "v.or:"+strings.Join(parts, ","))
	}
	if cursor != "" {
		vals.Set("cursor", cursor)
	}
	u.RawQuery = vals.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", source.DefaultUA)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://re.kufar.by")
	req.Header.Set("Referer", "https://re.kufar.by/")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("kufar: status %d: %s", resp.StatusCode, truncate(body, 200))
	}

	var parsed apiResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, "", err
	}

	out := make([]model.Listing, 0, len(parsed.Ads))
	for _, a := range parsed.Ads {
		price := priceFromCalculator(a, "USD")
		if price == 0 {
			price = parsePriceCents(a.PriceUSD)
		}
		rooms := paramRooms(a.AdParameters)
		addr := paramExact(a.AccountParameters, "address")
		if addr == "" {
			addr = paramExact(a.AdParameters, "address")
		}
		district := paramExact(a.AdParameters, "re_district")
		if district == "" {
			district = paramExact(a.AdParameters, "area")
		}
		metro := paramExact(a.AdParameters, "metro")
		owner := !a.CompanyAd
		photos := firstKufarPhotos(a.Images)

		link := a.AdLink
		if link == "" {
			link = fmt.Sprintf("https://re.kufar.by/vi/%d", a.AdID)
		}
		created, _ := time.Parse(time.RFC3339, a.ListTime)
		raw := strings.ToLower(a.Subject + " " + a.BodyShort + " " + addr + " " + district + " " + metro)
		out = append(out, model.Listing{
			Source:     model.SourceKufar,
			ExternalID: strconv.FormatInt(a.AdID, 10),
			URL:        link,
			Title:      a.Subject,
			PriceUSD:   price,
			Rooms:      rooms,
			Address:    addr,
			District:   district,
			Metro:      metro,
			Owner:      owner,
			Photos:     photos,
			RawText:    raw,
			CreatedAt:  created,
			LastTimeUp: created,
		})
	}

	next := ""
	for _, p := range parsed.Pagination.Pages {
		if p.Token != "" && p.Token != cursor {
			// pick page num == current+1 roughly: pages include tokens
		}
	}
	// Kufar returns pages with tokens; take the next page token after current
	next = nextCursor(parsed, cursor)
	return out, next, nil
}

func nextCursor(parsed apiResp, current string) string {
	pages := parsed.Pagination.Pages
	if len(pages) == 0 {
		return ""
	}
	if current == "" {
		// first page often has empty token for page 1; find page 2
		for _, p := range pages {
			if p.Num == 2 && p.Token != "" {
				return p.Token
			}
		}
		if len(pages) > 1 && pages[1].Token != "" {
			return pages[1].Token
		}
		return ""
	}
	for i, p := range pages {
		if p.Token == current && i+1 < len(pages) {
			return pages[i+1].Token
		}
	}
	return ""
}

func firstKufarPhotos(images []apiImage) []string {
	for _, img := range images {
		if img.Path == "" {
			continue
		}
		return []string{kufarImageURL(img.Path)}
	}
	return nil
}

func kufarImageURL(path string) string {
	path = strings.TrimPrefix(path, "/")
	if strings.HasPrefix(path, "http") {
		return path
	}
	return "https://rms.kufar.by/v1/gallery/" + path
}

func parsePriceCents(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	// Kufar often stores price as integer cents string, e.g. "45000" = $450.00
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		f, _ := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
		return f
	}
	if n > 1000 {
		return float64(n) / 100.0
	}
	return float64(n)
}

func priceFromCalculator(a apiAd, currency string) float64 {
	for _, c := range a.Calculator {
		if strings.EqualFold(c.Currency, currency) {
			return parsePriceCents(c.Price)
		}
	}
	return 0
}

func paramExact(params []apiParam, key string) string {
	for _, p := range params {
		if p.P == key || p.PU == key {
			if vl, ok := p.VL.(string); ok && vl != "" {
				return vl
			}
			if v, ok := p.V.(string); ok && v != "" {
				return v
			}
		}
	}
	return ""
}

func paramRooms(params []apiParam) int {
	for _, p := range params {
		if p.PU == "rms" || p.P == "rooms" {
			switch v := p.V.(type) {
			case float64:
				return int(v)
			case string:
				n, _ := strconv.Atoi(v)
				return n
			case []interface{}:
				if len(v) > 0 {
					switch x := v[0].(type) {
					case float64:
						return int(x)
					case string:
						n, _ := strconv.Atoi(x)
						return n
					}
				}
			}
			if vl, ok := p.VL.(string); ok {
				fields := strings.Fields(vl)
				if len(fields) > 0 {
					n, _ := strconv.Atoi(fields[0])
					return n
				}
			}
		}
	}
	return 0
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}
