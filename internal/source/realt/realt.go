package realt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/source"
)

const minskTownUUID = "4cb07174-7b00-11eb-8943-0cc47adabd66"

type Source struct {
	client *http.Client
}

func New(client *http.Client) *Source {
	if client == nil {
		client = source.NewHTTPClient()
	}
	return &Source{client: client}
}

func (s *Source) Name() string { return model.SourceRealt }

const searchQuery = `
query searchObjects($data: GetObjectsByAddressInput!) {
  searchObjects(data: $data) {
    success
    body {
      pagination { page pageSize totalCount }
      results {
        uuid
        code
        title
        price
        priceCurrency
        rooms
        address
        areaTotal
        storey
        images
        contactPhones
        createdAt
        updatedAt
      }
    }
  }
}`

type gqlReq struct {
	Query     string      `json:"query"`
	Variables interface{} `json:"variables"`
}

type gqlResp struct {
	Data struct {
		SearchObjects struct {
			Success bool `json:"success"`
			Body    struct {
				Pagination struct {
					Page       int `json:"page"`
					PageSize   int `json:"pageSize"`
					TotalCount int `json:"totalCount"`
				} `json:"pagination"`
				Results []gqlObj `json:"results"`
			} `json:"body"`
		} `json:"searchObjects"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type gqlObj struct {
	UUID          string          `json:"uuid"`
	Code          json.RawMessage `json:"code"`
	Title         string          `json:"title"`
	Price         float64         `json:"price"`
	PriceCurrency int             `json:"priceCurrency"`
	Rooms         json.RawMessage `json:"rooms"`
	Address       string          `json:"address"`
	Images        json.RawMessage `json:"images"`
	CreatedAt     string          `json:"createdAt"`
	UpdatedAt     string          `json:"updatedAt"`
}

func (s *Source) Fetch(ctx context.Context, q model.Query) ([]model.Listing, error) {
	var all []model.Listing
	for page := 1; page <= 3; page++ {
		list, total, err := s.fetchPage(ctx, q, page)
		if err != nil {
			return all, err
		}
		all = append(all, list...)
		if len(list) == 0 || len(all) >= total {
			break
		}
	}
	return all, nil
}

func (s *Source) fetchPage(ctx context.Context, q model.Query, page int) ([]model.Listing, int, error) {
	rooms := make([]string, 0, len(q.Rooms))
	for _, r := range q.Rooms {
		rooms = append(rooms, strconv.Itoa(r))
	}
	where := map[string]interface{}{
		"category":  2,
		"addressV2": []map[string]string{{"townUuid": minskTownUUID}},
	}
	if len(rooms) > 0 {
		where["rooms"] = rooms
	}
	if q.PriceMin > 0 {
		where["priceFrom"] = strconv.Itoa(q.PriceMin)
	}
	if q.PriceMax > 0 {
		where["priceTo"] = strconv.Itoa(q.PriceMax)
	}

	payload := gqlReq{
		Query: searchQuery,
		Variables: map[string]interface{}{
			"data": map[string]interface{}{
				"where": where,
				"pagination": map[string]int{
					"page":     page,
					"pageSize": 30,
				},
				"sort": map[string]string{
					"by":    "createdAt",
					"order": "DESC",
				},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://realt.by/bff/graphql", bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", source.DefaultUA)
	req.Header.Set("Origin", "https://realt.by")
	req.Header.Set("Referer", "https://realt.by/rent/flat-for-long/")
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
		return nil, 0, fmt.Errorf("realt: status %d: %s", resp.StatusCode, truncate(body, 200))
	}

	var parsed gqlResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}
	if len(parsed.Errors) > 0 {
		return nil, 0, fmt.Errorf("realt graphql: %s", parsed.Errors[0].Message)
	}

	results := parsed.Data.SearchObjects.Body.Results
	out := make([]model.Listing, 0, len(results))
	for _, o := range results {
		priceUSD := toUSD(o.Price, o.PriceCurrency)
		code := rawToString(o.Code)
		extID := o.UUID
		if extID == "" {
			extID = code
		}
		link := fmt.Sprintf("https://realt.by/rent-flat-for-long/object/%s/", code)
		if code == "" {
			link = "https://realt.by/"
		}
		roomsN := rawToInt(o.Rooms)
		photos := parseImages(o.Images)
		created, _ := time.Parse(time.RFC3339, o.CreatedAt)
		updated, _ := time.Parse(time.RFC3339, o.UpdatedAt)
		if updated.IsZero() {
			updated = created
		}
		title := o.Title
		if title == "" {
			title = o.Address
		}
		rawText := strings.ToLower(title + " " + o.Address)
		out = append(out, model.Listing{
			Source:     model.SourceRealt,
			ExternalID: extID,
			URL:        link,
			Title:      title,
			PriceUSD:   priceUSD,
			Rooms:      roomsN,
			Address:    o.Address,
			Photos:     photos,
			RawText:    rawText,
			CreatedAt:  created,
			LastTimeUp: updated,
		})
	}
	return out, parsed.Data.SearchObjects.Body.Pagination.TotalCount, nil
}

func toUSD(price float64, currency int) float64 {
	switch currency {
	case 840: // USD
		return price
	case 978: // EUR rough
		return price * 1.08
	case 933: // BYN rough
		return price / 3.2
	default:
		return price
	}
}

func parseImages(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var strs []string
	if err := json.Unmarshal(raw, &strs); err == nil {
		for _, s := range strs {
			if s != "" {
				return []string{absRealtImage(s)}
			}
		}
	}
	var objs []map[string]interface{}
	if err := json.Unmarshal(raw, &objs); err == nil {
		for _, o := range objs {
			for _, key := range []string{"url", "src", "path", "large", "medium", "small"} {
				if v, ok := o[key].(string); ok && v != "" {
					return []string{absRealtImage(v)}
				}
			}
		}
	}
	return nil
}

func absRealtImage(s string) string {
	if strings.HasPrefix(s, "http") {
		return s
	}
	if strings.HasPrefix(s, "//") {
		return "https:" + s
	}
	if strings.HasPrefix(s, "/") {
		return "https://realt.by" + s
	}
	return "https://realt.by/" + s
}

func rawToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	var i int64
	if err := json.Unmarshal(raw, &i); err == nil {
		return strconv.FormatInt(i, 10)
	}
	return strings.Trim(string(raw), `"`)
}

func rawToInt(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var i int
	if err := json.Unmarshal(raw, &i); err == nil {
		return i
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		n, _ := strconv.Atoi(s)
		return n
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int(f)
	}
	return 0
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}
