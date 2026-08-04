package matcher_test

import (
	"testing"

	"github.com/keksk/hata-tracker/internal/matcher"
	"github.com/keksk/hata-tracker/internal/model"
)

func TestMatchBasic(t *testing.T) {
	f := model.Filter{
		Rooms:     []int{2},
		PriceMin:  100,
		PriceMax:  500,
		Sources:   []string{model.SourceOnliner},
		Enabled:   true,
		Furniture: model.FurnitureAny,
	}
	l := model.Listing{
		Source:   model.SourceOnliner,
		PriceUSD: 450,
		Rooms:    2,
		Owner:    true,
		RawText:  "минск малиновка мебель",
		Title:    "2 комн",
	}
	if !matcher.Match(l, f) {
		t.Fatal("expected match")
	}
	l.PriceUSD = 600
	if matcher.Match(l, f) {
		t.Fatal("expected price reject")
	}
}

func TestMatchKeywords(t *testing.T) {
	f := model.Filter{
		Sources:         []string{model.SourceKufar},
		Enabled:         true,
		Furniture:       model.FurnitureAny,
		Keywords:        []string{"мебел"},
		ExcludeKeywords: []string{"агент"},
	}
	ok := model.Listing{Source: model.SourceKufar, RawText: "с мебелью рядом метро", PriceUSD: 300, Rooms: 1}
	bad := model.Listing{Source: model.SourceKufar, RawText: "с мебелью от агентства", PriceUSD: 300, Rooms: 1}
	if !matcher.Match(ok, f) {
		t.Fatal("expected keyword match")
	}
	if matcher.Match(bad, f) {
		t.Fatal("expected exclude")
	}
}

func TestAggregateQuery(t *testing.T) {
	q := matcher.AggregateQuery([]model.Filter{
		{Enabled: true, Rooms: []int{1}, PriceMin: 100, PriceMax: 400, OwnerOnly: true},
		{Enabled: true, Rooms: []int{2}, PriceMin: 50, PriceMax: 600, OwnerOnly: false},
	})
	if q.PriceMin != 50 || q.PriceMax != 600 {
		t.Fatalf("price aggregate: %+v", q)
	}
	if q.OwnerOnly {
		t.Fatal("ownerOnly should be false when any user allows agents")
	}
}
