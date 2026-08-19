package matcher

import (
	"strings"

	"github.com/keksk/hata-tracker/internal/model"
)

func Match(l model.Listing, f model.Filter) bool {
	if !matchCore(l, f) {
		return false
	}
	if f.PriceMin > 0 && l.PriceUSD < float64(f.PriceMin) {
		return false
	}
	if f.PriceMax > 0 && l.PriceUSD > float64(f.PriceMax) {
		return false
	}
	return true
}

func matchCore(l model.Listing, f model.Filter) bool {
	if !f.Enabled {
		return false
	}
	if !sourceAllowed(l.Source, f.Sources) {
		return false
	}
	if len(f.Rooms) > 0 && !roomsMatch(f.Rooms, l.Rooms) {
		return false
	}
	if f.OwnerOnly && !l.Owner {
		return false
	}
	if !matchFurniture(l, f.Furniture) {
		return false
	}
	if len(f.Districts) > 0 && !matchAny(l.District+" "+l.Address+" "+l.RawText, f.Districts) {
		return false
	}
	if len(f.Metro) > 0 && !matchMetro(l, f.Metro) {
		return false
	}
	text := strings.ToLower(l.RawText + " " + l.Title + " " + l.Address)
	for _, kw := range f.Keywords {
		kw = strings.ToLower(strings.TrimSpace(kw))
		if kw == "" {
			continue
		}
		if !strings.Contains(text, kw) {
			return false
		}
	}
	for _, kw := range f.ExcludeKeywords {
		kw = strings.ToLower(strings.TrimSpace(kw))
		if kw == "" {
			continue
		}
		if strings.Contains(text, kw) {
			return false
		}
	}
	return true
}

func sourceAllowed(src string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if a == src {
			return true
		}
	}
	return false
}

// roomsMatch treats filter value 4 as "4+" (4 or more rooms).
func roomsMatch(filterRooms []int, listingRooms int) bool {
	for _, r := range filterRooms {
		if r >= 4 && listingRooms >= 4 {
			return true
		}
		if r == listingRooms {
			return true
		}
	}
	return false
}

func matchFurniture(l model.Listing, pref model.FurniturePreference) bool {
	switch pref {
	case model.FurnitureYes:
		if l.Furniture != nil {
			return *l.Furniture
		}
		return strings.Contains(l.RawText, "мебел") || strings.Contains(l.RawText, "с мебел")
	case model.FurnitureNo:
		if l.Furniture != nil {
			return !*l.Furniture
		}
		return strings.Contains(l.RawText, "без мебел") || strings.Contains(l.RawText, "немеблир")
	default:
		return true
	}
}

func matchAny(haystack string, needles []string) bool {
	h := strings.ToLower(haystack)
	for _, n := range needles {
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" && strings.Contains(h, n) {
			return true
		}
	}
	return false
}

func matchMetro(l model.Listing, metro []string) bool {
	hay := strings.ToLower(l.Metro + " " + l.Address + " " + l.RawText + " " + l.Title)
	for _, m := range metro {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "" {
			continue
		}
		// line filters: for non-onliner sources just soft-match common words
		switch m {
		case "red_line", "red", "красная", "красная линия":
			if strings.Contains(hay, "красн") {
				return true
			}
			// if listing has no metro info, don't reject solely on line for soft match —
			// require explicit station or metro field; line-only is mainly for Onliner API fetch
			continue
		case "blue_line", "blue", "синяя", "синяя линия":
			if strings.Contains(hay, "син") {
				return true
			}
			continue
		case "green_line", "green", "зеленая", "зелёная", "зеленая линия", "зелёная линия":
			if strings.Contains(hay, "зелен") || strings.Contains(hay, "зелён") {
				return true
			}
			continue
		}
		if strings.Contains(hay, m) {
			return true
		}
	}
	// If only line filters were set and none matched soft text, still allow when metro empty
	// (API already narrowed Onliner). For station names, require a hit.
	onlyLines := true
	for _, m := range metro {
		ml := strings.ToLower(strings.TrimSpace(m))
		if ml == "" {
			continue
		}
		if !isLineToken(ml) {
			onlyLines = false
			break
		}
	}
	return onlyLines
}

func isLineToken(m string) bool {
	switch m {
	case "red_line", "red", "красная", "красная линия",
		"blue_line", "blue", "синяя", "синяя линия",
		"green_line", "green", "зеленая", "зелёная", "зеленая линия", "зелёная линия":
		return true
	}
	return false
}

// WideQuery is the API fetch scope. User filters are never sent to sources.
func WideQuery() model.Query {
	return model.Query{}
}

// AggregateQuery keeps the old name for call sites; filters are local-only.
func AggregateQuery(_ []model.Filter) model.Query {
	return WideQuery()
}
