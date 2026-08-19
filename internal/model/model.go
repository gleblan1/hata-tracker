package model

import "time"

const (
	SourceOnliner = "onliner"
	SourceKufar   = "kufar"
	SourceRealt   = "realt"
)

type FurniturePreference string

const (
	FurnitureAny FurniturePreference = "any"
	FurnitureYes FurniturePreference = "yes"
	FurnitureNo  FurniturePreference = "no"
)

// User is a registered Telegram user.
type User struct {
	ID         int64
	TelegramID int64
	ChatID     int64
	Active     bool
	CreatedAt  time.Time
}

// Filter is one active filter profile per user.
type Filter struct {
	UserID           int64
	Rooms            []int
	PriceMin         int
	PriceMax         int
	Districts        []string
	Metro            []string
	OwnerOnly        bool
	Furniture        FurniturePreference
	Keywords         []string
	ExcludeKeywords  []string
	Sources          []string
	Enabled          bool
}

// DefaultFilter returns sensible Minsk rental defaults.
func DefaultFilter(userID int64) Filter {
	return Filter{
		UserID:    userID,
		Rooms:     []int{1, 2},
		PriceMin:  0,
		PriceMax:  500,
		Districts: nil,
		Metro:     nil,
		OwnerOnly: false,
		Furniture: FurnitureAny,
		Keywords:  nil,
		ExcludeKeywords: nil,
		Sources:   []string{SourceOnliner, SourceKufar, SourceRealt},
		Enabled:   true,
	}
}

// Listing is a normalized apartment ad from any source.
type Listing struct {
	Source     string
	ExternalID string
	URL        string
	Title      string
	PriceUSD   float64
	Rooms      int
	Address    string
	District   string
	Metro      string
	Owner      bool
	Furniture  *bool // nil = unknown
	Photos     []string
	RawText    string
	CreatedAt  time.Time
	LastTimeUp time.Time // bump / return-from-archive signal when available
}

// Query is source-level fetch scope only (city / category live in adapters).
// All user filters (rooms, price, metro, owner, keywords, …) are applied locally.
type Query struct{}
