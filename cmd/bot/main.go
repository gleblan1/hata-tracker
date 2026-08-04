package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/keksk/hata-tracker/internal/bot"
	"github.com/keksk/hata-tracker/internal/config"
	"github.com/keksk/hata-tracker/internal/poller"
	"github.com/keksk/hata-tracker/internal/source"
	"github.com/keksk/hata-tracker/internal/source/kufar"
	"github.com/keksk/hata-tracker/internal/source/onliner"
	"github.com/keksk/hata-tracker/internal/source/realt"
	"github.com/keksk/hata-tracker/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	api, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		log.Fatalf("telegram: %v", err)
	}
	log.Printf("authorized as @%s", api.Self.UserName)

	httpClient := source.NewHTTPClient()
	sources := []source.Source{
		onliner.New(httpClient),
		kufar.New(httpClient),
		realt.New(httpClient),
	}

	p := &poller.Poller{
		Store:            st,
		Sources:          sources,
		Bot:              api,
		Interval:         cfg.PollInterval,
		MaxListingAge:    cfg.MaxListingAge,
		MaxAlertsPerTick: cfg.MaxAlertsPerTick,
		ReappearAfter:    cfg.ReappearAfter,
		Log:              log.Default(),
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go p.Run(ctx)

	b := &bot.Bot{
		API:    api,
		Store:  st,
		Poller: p,
		Log:    log.Default(),
	}
	if err := b.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatalf("bot: %v", err)
	}
	log.Println("shutdown")
}
