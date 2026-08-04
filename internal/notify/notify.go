package notify

import (
	"fmt"
	"html"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/keksk/hata-tracker/internal/model"
)

type Sender interface {
	Send(c tgbotapi.Chattable) (tgbotapi.Message, error)
}

func SendListing(bot Sender, chatID int64, l model.Listing) error {
	caption := FormatCaption(l)
	markup := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonURL("Открыть объявление", l.URL),
		),
	)

	if len(l.Photos) > 0 && l.Photos[0] != "" {
		photo := tgbotapi.NewPhoto(chatID, tgbotapi.FileURL(l.Photos[0]))
		photo.Caption = caption
		photo.ParseMode = "HTML"
		photo.ReplyMarkup = markup
		if _, err := bot.Send(photo); err == nil {
			return nil
		}
		// fallback to text below
	}

	msg := tgbotapi.NewMessage(chatID, caption)
	msg.ParseMode = "HTML"
	msg.DisableWebPagePreview = true
	msg.ReplyMarkup = markup
	_, err := bot.Send(msg)
	return err
}

func FormatCaption(l model.Listing) string {
	rooms := "комната"
	if l.Rooms > 0 {
		rooms = fmt.Sprintf("%d комн.", l.Rooms)
	}
	src := sourceLabel(l.Source)
	var b strings.Builder
	fmt.Fprintf(&b, "🏘 <b>%s</b> · $%.0f · %s\n", html.EscapeString(rooms), l.PriceUSD, html.EscapeString(src))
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
