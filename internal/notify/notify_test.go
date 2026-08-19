package notify

import (
	"encoding/json"
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/keksk/hata-tracker/internal/model"
)

type fakeBot struct {
	chats    []tgbotapi.Chattable
	groups   []tgbotapi.MediaGroupConfig
	groupErr error
	sendErr  error
}

func (f *fakeBot) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	if f.sendErr != nil {
		return tgbotapi.Message{}, f.sendErr
	}
	f.chats = append(f.chats, c)
	return tgbotapi.Message{}, nil
}

func (f *fakeBot) SendMediaGroup(cfg tgbotapi.MediaGroupConfig) ([]tgbotapi.Message, error) {
	if f.groupErr != nil {
		return nil, f.groupErr
	}
	f.groups = append(f.groups, cfg)
	return []tgbotapi.Message{{}}, nil
}

func TestSendAlertAlbum(t *testing.T) {
	bot := &fakeBot{}
	l := model.Listing{
		Source: model.SourceKufar,
		URL:    "https://re.kufar.by/vi/1",
		Title:  "Квартира",
		Photos: []string{
			"https://example.com/1.jpg",
			"https://example.com/2.jpg",
			"https://example.com/3.jpg",
			"https://example.com/4.jpg",
			"https://example.com/5.jpg",
			"https://example.com/6.jpg",
		},
		PriceUSD: 400,
		Rooms:    1,
	}
	if err := SendAlert(bot, 42, l, AlertNew, 0); err != nil {
		t.Fatal(err)
	}
	if len(bot.groups) != 1 {
		t.Fatalf("expected 1 album, got %d (sends=%d)", len(bot.groups), len(bot.chats))
	}
	if n := len(bot.groups[0].Media); n != 5 {
		t.Fatalf("expected 5 photos, got %d", n)
	}
	first, ok := bot.groups[0].Media[0].(tgbotapi.InputMediaPhoto)
	if !ok {
		t.Fatalf("first media type %T", bot.groups[0].Media[0])
	}
	if first.Caption != "" {
		t.Fatalf("album should not carry caption, got %q", first.Caption)
	}
	if len(bot.chats) != 1 {
		t.Fatalf("expected details+keyboard message after album, got %d", len(bot.chats))
	}
	msg, ok := bot.chats[0].(tgbotapi.MessageConfig)
	if !ok {
		t.Fatalf("follow-up type %T", bot.chats[0])
	}
	if !strings.Contains(msg.Text, "Открыть объявление") {
		t.Fatalf("caption should include open link: %q", msg.Text)
	}
	if _, ok := msg.ReplyMarkup.(persistentKeyboard); !ok {
		t.Fatalf("follow-up should restore action keyboard, got %T", msg.ReplyMarkup)
	}
}

func TestSendAlertSinglePhoto(t *testing.T) {
	bot := &fakeBot{}
	l := model.Listing{
		URL:      "https://r.onliner.by/ak/apartments/1",
		Photos:   []string{"https://example.com/1.jpg"},
		PriceUSD: 300,
		Rooms:    2,
	}
	if err := SendAlert(bot, 7, l, AlertNew, 0); err != nil {
		t.Fatal(err)
	}
	if len(bot.groups) != 0 {
		t.Fatalf("single photo should not use album, got %d groups", len(bot.groups))
	}
	if len(bot.chats) != 1 {
		t.Fatalf("expected 1 send, got %d", len(bot.chats))
	}
}

func TestActionKeyboardPersistent(t *testing.T) {
	raw, err := json.Marshal(ActionKeyboard())
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, `"is_persistent":true`) {
		t.Fatalf("expected persistent keyboard JSON, got %s", s)
	}
	if !strings.Contains(s, "Фильтры") {
		t.Fatalf("expected action buttons, got %s", s)
	}
}

func TestWithOpenLink(t *testing.T) {
	got := withOpenLink("hello", "https://example.com/a?x=1&y=2")
	if !strings.Contains(got, `href="https://example.com/a?x=1&amp;y=2"`) {
		t.Fatalf("escaped href missing: %q", got)
	}
}
