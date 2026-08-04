package bot

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/keksk/hata-tracker/internal/model"
	"github.com/keksk/hata-tracker/internal/notify"
	"github.com/keksk/hata-tracker/internal/poller"
	"github.com/keksk/hata-tracker/internal/store"
)

type Bot struct {
	API    *tgbotapi.BotAPI
	Store  *store.Store
	Poller *poller.Poller
	Log    *log.Logger
}

func (b *Bot) Run(ctx context.Context) error {
	if b.Log == nil {
		b.Log = log.Default()
	}
	if err := b.registerCommands(); err != nil {
		b.Log.Printf("set commands: %v", err)
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := b.API.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			b.API.StopReceivingUpdates()
			return ctx.Err()
		case upd, ok := <-updates:
			if !ok {
				return nil
			}
			b.handleUpdate(ctx, upd)
		}
	}
}

func (b *Bot) registerCommands() error {
	cmds := []tgbotapi.BotCommand{
		{Command: "start", Description: "Старт и меню"},
		{Command: "filters", Description: "Текущие фильтры"},
		{Command: "rooms", Description: "Число комнат"},
		{Command: "price", Description: "Цена USD: /price 200 500"},
		{Command: "metro", Description: "Линии метро"},
		{Command: "district", Description: "Районы"},
		{Command: "owner", Description: "Только собственник"},
		{Command: "sources", Description: "Источники"},
		{Command: "keywords", Description: "Ключевые слова"},
		{Command: "furniture", Description: "Мебель: any|yes|no"},
		{Command: "on", Description: "Включить алерты"},
		{Command: "off", Description: "Выключить алерты"},
		{Command: "test", Description: "Тестовая выдача"},
		{Command: "help", Description: "Справка"},
		{Command: "menu", Description: "Показать кнопки"},
	}
	_, err := b.API.Request(tgbotapi.NewSetMyCommands(cmds...))
	return err
}

func mainKeyboard() tgbotapi.ReplyKeyboardMarkup {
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
	return kb
}

func (b *Bot) handleUpdate(ctx context.Context, upd tgbotapi.Update) {
	if upd.CallbackQuery != nil {
		b.handleCallback(ctx, upd.CallbackQuery)
		return
	}
	if upd.Message == nil {
		return
	}
	chatID := upd.Message.Chat.ID
	from := upd.Message.From
	if from == nil {
		return
	}
	user, err := b.Store.UpsertUser(from.ID, chatID)
	if err != nil {
		b.Log.Printf("upsert user: %v", err)
		b.reply(chatID, "Ошибка сохранения пользователя.")
		return
	}

	if upd.Message.IsCommand() {
		cmd := upd.Message.Command()
		args := strings.TrimSpace(upd.Message.CommandArguments())
		b.dispatchCommand(ctx, user, cmd, args)
		return
	}

	b.handleButton(ctx, user, strings.TrimSpace(upd.Message.Text))
}

func (b *Bot) dispatchCommand(ctx context.Context, user *model.User, cmd, args string) {
	chatID := user.ChatID
	switch cmd {
	case "start", "menu":
		b.cmdStart(chatID)
	case "filters":
		b.cmdFilters(user)
	case "rooms":
		b.cmdRooms(chatID)
	case "price":
		b.cmdPrice(user, args)
	case "metro":
		b.cmdMetro(chatID)
	case "district":
		b.cmdDistrict(chatID)
	case "owner":
		b.cmdOwner(user)
	case "keywords":
		b.cmdKeywords(user, args)
	case "sources":
		b.cmdSources(chatID, user)
	case "on":
		_ = b.Store.SetUserActive(user.ID, true)
		b.enableFilter(user.ID, true)
		b.reply(chatID, "Алерты включены ✅")
	case "off":
		_ = b.Store.SetUserActive(user.ID, false)
		b.reply(chatID, "Алерты выключены ⏸")
	case "test":
		b.cmdTest(ctx, user)
	case "furniture":
		b.cmdFurniture(user, args)
	case "help":
		b.cmdStart(chatID)
	default:
		b.reply(chatID, "Неизвестная команда. Нажми «❓ Помощь» или /help")
	}
}

func (b *Bot) handleButton(ctx context.Context, user *model.User, text string) {
	switch text {
	case "📋 Фильтры":
		b.cmdFilters(user)
	case "🔎 Тест":
		b.cmdTest(ctx, user)
	case "🏠 Комнаты":
		b.cmdRooms(user.ChatID)
	case "💰 Цена":
		b.reply(user.ChatID, "Отправь: /price МИН МАКС\nПример: /price 200 500")
	case "📡 Источники":
		b.cmdSources(user.ChatID, user)
	case "🚇 Метро":
		b.cmdMetro(user.ChatID)
	case "📍 Районы":
		b.cmdDistrict(user.ChatID)
	case "👤 Собственник":
		b.cmdOwner(user)
	case "✅ Алерты вкл":
		_ = b.Store.SetUserActive(user.ID, true)
		b.enableFilter(user.ID, true)
		b.reply(user.ChatID, "Алерты включены ✅")
	case "⏸ Алерты выкл":
		_ = b.Store.SetUserActive(user.ID, false)
		b.reply(user.ChatID, "Алерты выключены ⏸")
	case "❓ Помощь":
		b.cmdStart(user.ChatID)
	default:
		// ignore free text (or price could be typed later)
	}
}

func (b *Bot) enableFilter(userID int64, enabled bool) {
	f, err := b.Store.GetFilter(userID)
	if err != nil || f == nil {
		return
	}
	f.Enabled = enabled
	_ = b.Store.SaveFilter(*f)
}

func (b *Bot) cmdStart(chatID int64) {
	text := `Hata Tracker — мониторинг аренды в Минске.

Источники: Onliner, Kufar, Realt.

Используй кнопки меню ниже или команды:
/filters /rooms /price 200 500 /metro /district
/owner /sources /keywords /furniture any|yes|no
/on /off /test /menu

Новые объявления приходят с фото в live-режиме.`
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyMarkup = mainKeyboard()
	if _, err := b.API.Send(msg); err != nil {
		b.Log.Printf("send: %v", err)
	}
}

func (b *Bot) cmdFilters(user *model.User) {
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		b.reply(user.ChatID, "Фильтр не найден.")
		return
	}
	status := "выкл"
	if user.Active && f.Enabled {
		status = "вкл"
	}
	text := fmt.Sprintf(`Фильтры (%s):
Комнаты: %s
Цена: $%d–$%d
Метро: %s
Районы: %s
Собственник: %v
Мебель: %s
Ключевые: %s
Исключить: %s
Источники: %s`,
		status,
		store.FormatRooms(f.Rooms),
		f.PriceMin, f.PriceMax,
		joinOrAny(f.Metro),
		joinOrAny(f.Districts),
		f.OwnerOnly,
		f.Furniture,
		joinOrAny(f.Keywords),
		joinOrAny(f.ExcludeKeywords),
		joinOrAny(f.Sources),
	)
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Комнаты", "menu:rooms"),
			tgbotapi.NewInlineKeyboardButtonData("Метро", "menu:metro"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Районы", "menu:district"),
			tgbotapi.NewInlineKeyboardButtonData("Источники", "menu:sources"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Собственник", "toggle:owner"),
		),
	)
	msg := tgbotapi.NewMessage(user.ChatID, text)
	msg.ReplyMarkup = kb
	_, _ = b.API.Send(msg)
}

func (b *Bot) cmdRooms(chatID int64) {
	kb := roomsKeyboard(nil)
	msg := tgbotapi.NewMessage(chatID, "Выберите комнаты (можно несколько), затем «Готово»:")
	msg.ReplyMarkup = kb
	_, _ = b.API.Send(msg)
}

func roomsKeyboard(selected []int) tgbotapi.InlineKeyboardMarkup {
	sel := map[int]bool{}
	for _, r := range selected {
		sel[r] = true
	}
	btn := func(r int, label string) tgbotapi.InlineKeyboardButton {
		mark := ""
		if sel[r] {
			mark = "✅ "
		}
		return tgbotapi.NewInlineKeyboardButtonData(mark+label, fmt.Sprintf("rooms:%d", r))
	}
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btn(1, "1"), btn(2, "2"), btn(3, "3"), btn(4, "4+")),
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData("Готово", "rooms:done")),
	)
}

func (b *Bot) cmdPrice(user *model.User, args string) {
	parts := strings.Fields(args)
	if len(parts) != 2 {
		b.reply(user.ChatID, "Использование: /price 200 500")
		return
	}
	min, err1 := strconv.Atoi(parts[0])
	max, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || min < 0 || max <= 0 || min > max {
		b.reply(user.ChatID, "Некорректный диапазон. Пример: /price 200 500")
		return
	}
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		b.reply(user.ChatID, "Фильтр не найден.")
		return
	}
	f.PriceMin, f.PriceMax = min, max
	if err := b.Store.SaveFilter(*f); err != nil {
		b.reply(user.ChatID, "Не удалось сохранить.")
		return
	}
	b.reply(user.ChatID, fmt.Sprintf("Цена: $%d–$%d", min, max))
}

func (b *Bot) cmdMetro(chatID int64) {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔴 Красная", "metro:red_line"),
			tgbotapi.NewInlineKeyboardButtonData("🔵 Синяя", "metro:blue_line"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🟢 Зелёная", "metro:green_line"),
			tgbotapi.NewInlineKeyboardButtonData("Очистить", "metro:clear"),
		),
	)
	msg := tgbotapi.NewMessage(chatID, "Линии метро (переключение):")
	msg.ReplyMarkup = kb
	_, _ = b.API.Send(msg)
}

func (b *Bot) cmdDistrict(chatID int64) {
	districts := []string{
		"Центральный", "Советский", "Первомайский", "Партизанский",
		"Заводской", "Ленинский", "Октябрьский", "Московский", "Фрунзенский",
		"Малиновка", "Каменная Горка", "Уручье", "Серебрянка", "Грушевка",
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	row := []tgbotapi.InlineKeyboardButton{}
	for i, d := range districts {
		row = append(row, tgbotapi.NewInlineKeyboardButtonData(d, "district:"+d))
		if len(row) == 2 || i == len(districts)-1 {
			rows = append(rows, row)
			row = nil
		}
	}
	rows = append(rows, []tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardButtonData("Очистить", "district:clear"),
	})
	msg := tgbotapi.NewMessage(chatID, "Районы / микрорайоны (переключение):")
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	_, _ = b.API.Send(msg)
}

func (b *Bot) cmdOwner(user *model.User) {
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		return
	}
	f.OwnerOnly = !f.OwnerOnly
	_ = b.Store.SaveFilter(*f)
	b.reply(user.ChatID, fmt.Sprintf("Только собственник: %v", f.OwnerOnly))
}

func (b *Bot) cmdKeywords(user *model.User, args string) {
	if args == "" {
		b.reply(user.ChatID, "Пример: /keywords +мебель +wifi -агентство\n/keywords clear — очистить")
		return
	}
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		return
	}
	if strings.EqualFold(args, "clear") {
		f.Keywords = nil
		f.ExcludeKeywords = nil
		_ = b.Store.SaveFilter(*f)
		b.reply(user.ChatID, "Ключевые слова очищены.")
		return
	}
	var include, exclude []string
	for _, tok := range strings.Fields(args) {
		switch {
		case strings.HasPrefix(tok, "+"):
			include = append(include, strings.TrimPrefix(tok, "+"))
		case strings.HasPrefix(tok, "-"):
			exclude = append(exclude, strings.TrimPrefix(tok, "-"))
		default:
			include = append(include, tok)
		}
	}
	f.Keywords = include
	f.ExcludeKeywords = exclude
	_ = b.Store.SaveFilter(*f)
	b.reply(user.ChatID, fmt.Sprintf("Ключевые: %s\nИсключить: %s", joinOrAny(include), joinOrAny(exclude)))
}

func (b *Bot) cmdFurniture(user *model.User, args string) {
	args = strings.ToLower(strings.TrimSpace(args))
	var pref model.FurniturePreference
	switch args {
	case "any", "yes", "no":
		pref = model.FurniturePreference(args)
	default:
		b.reply(user.ChatID, "Использование: /furniture any|yes|no")
		return
	}
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		return
	}
	f.Furniture = pref
	_ = b.Store.SaveFilter(*f)
	b.reply(user.ChatID, "Мебель: "+string(pref))
}

func (b *Bot) cmdSources(chatID int64, user *model.User) {
	f, _ := b.Store.GetFilter(user.ID)
	kb := sourcesKeyboard(f)
	msg := tgbotapi.NewMessage(chatID, "Источники (переключение):")
	msg.ReplyMarkup = kb
	_, _ = b.API.Send(msg)
}

func sourcesKeyboard(f *model.Filter) tgbotapi.InlineKeyboardMarkup {
	has := map[string]bool{}
	if f != nil {
		for _, s := range f.Sources {
			has[s] = true
		}
	}
	mark := func(s, label string) string {
		if has[s] {
			return "✅ " + label
		}
		return label
	}
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(mark(model.SourceOnliner, "Onliner"), "src:onliner"),
			tgbotapi.NewInlineKeyboardButtonData(mark(model.SourceKufar, "Kufar"), "src:kufar"),
			tgbotapi.NewInlineKeyboardButtonData(mark(model.SourceRealt, "Realt"), "src:realt"),
		),
	)
}

func (b *Bot) cmdTest(ctx context.Context, user *model.User) {
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		b.reply(user.ChatID, "Фильтр не найден.")
		return
	}
	b.reply(user.ChatID, "Ищу объявления…")
	list, err := b.Poller.FetchMatching(ctx, *f, 3)
	if err != nil {
		b.reply(user.ChatID, "Ошибка поиска: "+err.Error())
		return
	}
	if len(list) == 0 {
		b.reply(user.ChatID, "Ничего не нашлось под текущий фильтр.")
		return
	}
	for _, l := range list {
		if err := notify.SendListing(b.API, user.ChatID, l); err != nil {
			b.Log.Printf("test send: %v", err)
		}
	}
}

func (b *Bot) handleCallback(ctx context.Context, cq *tgbotapi.CallbackQuery) {
	_ = ctx
	if cq.From == nil || cq.Message == nil {
		return
	}
	chatID := cq.Message.Chat.ID
	user, err := b.Store.UpsertUser(cq.From.ID, chatID)
	if err != nil {
		return
	}
	f, err := b.Store.GetFilter(user.ID)
	if err != nil || f == nil {
		return
	}
	data := cq.Data
	ack := ""

	switch {
	case data == "menu:rooms":
		edit := tgbotapi.NewEditMessageReplyMarkup(chatID, cq.Message.MessageID, roomsKeyboard(f.Rooms))
		_, _ = b.API.Request(edit)
	case data == "menu:metro":
		b.cmdMetro(chatID)
	case data == "menu:district":
		b.cmdDistrict(chatID)
	case data == "menu:sources":
		edit := tgbotapi.NewEditMessageReplyMarkup(chatID, cq.Message.MessageID, sourcesKeyboard(f))
		_, _ = b.API.Request(edit)
	case data == "toggle:owner":
		f.OwnerOnly = !f.OwnerOnly
		_ = b.Store.SaveFilter(*f)
		ack = fmt.Sprintf("Собственник: %v", f.OwnerOnly)
	case strings.HasPrefix(data, "rooms:"):
		arg := strings.TrimPrefix(data, "rooms:")
		if arg == "done" {
			ack = "Комнаты: " + store.FormatRooms(f.Rooms)
		} else {
			r, _ := strconv.Atoi(arg)
			if r == 4 {
				// treat 4 as 4+
			}
			f.Rooms = toggleInt(f.Rooms, r)
			_ = b.Store.SaveFilter(*f)
			edit := tgbotapi.NewEditMessageReplyMarkup(chatID, cq.Message.MessageID, roomsKeyboard(f.Rooms))
			_, _ = b.API.Request(edit)
		}
	case strings.HasPrefix(data, "metro:"):
		arg := strings.TrimPrefix(data, "metro:")
		if arg == "clear" {
			f.Metro = nil
		} else {
			f.Metro = toggleStr(f.Metro, arg)
		}
		_ = b.Store.SaveFilter(*f)
		ack = "Метро: " + joinOrAny(f.Metro)
	case strings.HasPrefix(data, "district:"):
		arg := strings.TrimPrefix(data, "district:")
		if arg == "clear" {
			f.Districts = nil
		} else {
			f.Districts = toggleStr(f.Districts, arg)
		}
		_ = b.Store.SaveFilter(*f)
		ack = "Районы: " + joinOrAny(f.Districts)
	case strings.HasPrefix(data, "src:"):
		src := strings.TrimPrefix(data, "src:")
		f.Sources = toggleStr(f.Sources, src)
		if len(f.Sources) == 0 {
			f.Sources = []string{model.SourceOnliner, model.SourceKufar, model.SourceRealt}
		}
		_ = b.Store.SaveFilter(*f)
		edit := tgbotapi.NewEditMessageReplyMarkup(chatID, cq.Message.MessageID, sourcesKeyboard(f))
		_, _ = b.API.Request(edit)
		ack = "Источники: " + joinOrAny(f.Sources)
	}

	cb := tgbotapi.NewCallback(cq.ID, ack)
	_, _ = b.API.Request(cb)
}

func (b *Bot) reply(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	if _, err := b.API.Send(msg); err != nil {
		b.Log.Printf("send: %v", err)
	}
}

func joinOrAny(xs []string) string {
	if len(xs) == 0 {
		return "—"
	}
	return strings.Join(xs, ", ")
}

func toggleInt(xs []int, v int) []int {
	out := make([]int, 0, len(xs)+1)
	found := false
	for _, x := range xs {
		if x == v {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		out = append(out, v)
	}
	return out
}

func toggleStr(xs []string, v string) []string {
	out := make([]string, 0, len(xs)+1)
	found := false
	for _, x := range xs {
		if x == v {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		out = append(out, v)
	}
	return out
}
