package notify

import (
	"fmt"
	"html"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/source"
)

type Sender interface {
	Send(c tgbotapi.Chattable) (tgbotapi.Message, error)
}

type mediaGroupSender interface {
	SendMediaGroup(tgbotapi.MediaGroupConfig) ([]tgbotapi.Message, error)
}

type AlertKind int

const (
	AlertNew AlertKind = iota
	AlertPriceChange
	AlertReappeared
)

func SendListing(bot Sender, chatID int64, l model.Listing) error {
	return SendAlert(bot, chatID, l, AlertNew, 0)
}

// ActionKeyboard is the persistent bottom menu with bot actions.
// is_persistent is not in telegram-bot-api v5, so it is added via embedding.
type persistentKeyboard struct {
	tgbotapi.ReplyKeyboardMarkup
	IsPersistent bool `json:"is_persistent"`
}

func ActionKeyboard() persistentKeyboard {
	kb := tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("📋 Фильтры"),
			tgbotapi.NewKeyboardButton("🔎 Тест"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🏠 Комнаты"),
			tgbotapi.NewKeyboardButton("💰 Цена"),
			tgbotapi.NewKeyboardButton("📡 Источники"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🚇 Метро"),
			tgbotapi.NewKeyboardButton("📍 Районы"),
			tgbotapi.NewKeyboardButton("👤 Собственник"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("✅ Алерты вкл"),
			tgbotapi.NewKeyboardButton("⏸ Алерты выкл"),
			tgbotapi.NewKeyboardButton("❓ Помощь"),
		),
	)
	kb.ResizeKeyboard = true
	return persistentKeyboard{ReplyKeyboardMarkup: kb, IsPersistent: true}
}

func SendAlert(bot Sender, chatID int64, l model.Listing, kind AlertKind, oldPrice float64) error {
	caption := withOpenLink(FormatCaption(l, kind, oldPrice), l.URL)
	photos := source.LimitPhotos(l.Photos, source.MaxPhotos)
	kb := ActionKeyboard()

	if len(photos) >= 2 {
		if err := sendAlbum(bot, chatID, photos, ""); err == nil {
			return sendListingText(bot, chatID, caption, kb)
		}
	}

	if len(photos) > 0 {
		photo := tgbotapi.NewPhoto(chatID, tgbotapi.FileURL(photos[0]))
		photo.Caption = caption
		photo.ParseMode = "HTML"
		photo.ReplyMarkup = kb
		if _, err := bot.Send(photo); err == nil {
			return nil
		}
	}

	return sendListingText(bot, chatID, caption, kb)
}

func sendListingText(bot Sender, chatID int64, caption string, kb persistentKeyboard) error {
	msg := tgbotapi.NewMessage(chatID, caption)
	msg.ParseMode = "HTML"
	msg.DisableWebPagePreview = true
	msg.ReplyMarkup = kb
	_, err := bot.Send(msg)
	return err
}

func sendAlbum(bot Sender, chatID int64, photos []string, caption string) error {
	mg, ok := bot.(mediaGroupSender)
	if !ok {
		return fmt.Errorf("media group not supported")
	}
	media := make([]interface{}, 0, len(photos))
	for i, u := range photos {
		p := tgbotapi.NewInputMediaPhoto(tgbotapi.FileURL(u))
		if i == 0 && caption != "" {
			p.Caption = caption
			p.ParseMode = "HTML"
		}
		media = append(media, p)
	}
	_, err := mg.SendMediaGroup(tgbotapi.NewMediaGroup(chatID, media))
	return err
}

func withOpenLink(caption, rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return caption
	}
	link := "\n\n<a href=\"" + html.EscapeString(rawURL) + "\">Открыть объявление</a>"
	max := 1024 - len(link)
	if max < 0 {
		return caption
	}
	if len(caption) > max {
		caption = caption[:max]
	}
	return strings.TrimSpace(caption) + link
}

func FormatCaption(l model.Listing, kind AlertKind, oldPrice float64) string {
	rooms := "комната"
	if l.Rooms > 0 {
		rooms = fmt.Sprintf("%d комн.", l.Rooms)
	}
	src := sourceLabel(l.Source)
	var b strings.Builder
	switch kind {
	case AlertPriceChange:
		arrow := "→"
		if l.PriceUSD < oldPrice {
			arrow = "↓"
		} else if l.PriceUSD > oldPrice {
			arrow = "↑"
		}
		fmt.Fprintf(&b, "💰 <b>Цена изменилась</b> · %s\n", html.EscapeString(src))
		fmt.Fprintf(&b, "$%.0f %s <b>$%.0f</b> · %s\n", oldPrice, arrow, l.PriceUSD, html.EscapeString(rooms))
	case AlertReappeared:
		fmt.Fprintf(&b, "♻️ <b>Снова активно</b> · %s\n", html.EscapeString(src))
		fmt.Fprintf(&b, "🏘 <b>%s</b> · $%.0f\n", html.EscapeString(rooms), l.PriceUSD)
		if oldPrice > 0 && pricesDifferNotify(oldPrice, l.PriceUSD) {
			fmt.Fprintf(&b, "Цена была $%.0f\n", oldPrice)
		}
	default:
		fmt.Fprintf(&b, "🏘 <b>%s</b> · $%.0f · %s\n", html.EscapeString(rooms), l.PriceUSD, html.EscapeString(src))
	}
	if title := strings.TrimSpace(l.Title); title != "" {
		fmt.Fprintf(&b, "%s\n", html.EscapeString(truncate(title, 120)))
	}
	locParts := make([]string, 0, 3)
	if l.Address != "" {
		locParts = append(locParts, l.Address)
	}
	if l.District != "" {
		locParts = append(locParts, l.District)
	}
	if l.Metro != "" {
		locParts = append(locParts, "м. "+l.Metro)
	}
	if len(locParts) > 0 {
		fmt.Fprintf(&b, "%s\n", html.EscapeString(strings.Join(locParts, " · ")))
	}
	if l.Owner {
		b.WriteString("Только собственник\n")
	}
	text := b.String()
	if len(text) > 1000 {
		text = text[:1000]
	}
	return strings.TrimSpace(text)
}

func sourceLabel(s string) string {
	switch s {
	case model.SourceOnliner:
		return "Onliner"
	case model.SourceKufar:
		return "Kufar"
	case model.SourceRealt:
		return "Realt"
	default:
		return s
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func pricesDifferNotify(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d >= 0.5
}
