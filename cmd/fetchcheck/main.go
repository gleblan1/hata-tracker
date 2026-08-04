//go:build integration

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/source"
	"github.com/keksk/hata-tracker/internal/source/kufar"
	"github.com/keksk/hata-tracker/internal/source/onliner"
	"github.com/keksk/hata-tracker/internal/source/realt"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	q := model.Query{Rooms: []int{2}, PriceMin: 100, PriceMax: 500}
	client := source.NewHTTPClient()
	sources := []source.Source{onliner.New(client), kufar.New(client), realt.New(client)}
	fail := false
	for _, s := range sources {
		list, err := s.Fetch(ctx, q)
		if err != nil {
			fmt.Printf("FAIL %s: %v\n", s.Name(), err)
			fail = true
			continue
		}
		photo := 0
		for _, l := range list {
			if len(l.Photos) > 0 {
				photo++
			}
		}
		fmt.Printf("OK %s: %d listings, %d with photo\n", s.Name(), len(list), photo)
		if len(list) > 0 {
			l := list[0]
			fmt.Printf("  sample: id=%s price=$%.0f rooms=%d photo=%v url=%s\n",
				l.ExternalID, l.PriceUSD, l.Rooms, len(l.Photos) > 0, l.URL)
		}
	}
	if fail {
		os.Exit(1)
	}
}
