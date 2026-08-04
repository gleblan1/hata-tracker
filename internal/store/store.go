package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/keksk/hata-tracker/internal/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  telegram_id INTEGER NOT NULL UNIQUE,
  chat_id INTEGER NOT NULL,
  active INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS filters (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  rooms TEXT NOT NULL DEFAULT '[]',
  price_min INTEGER NOT NULL DEFAULT 0,
  price_max INTEGER NOT NULL DEFAULT 500,
  districts TEXT NOT NULL DEFAULT '[]',
  metro TEXT NOT NULL DEFAULT '[]',
  owner_only INTEGER NOT NULL DEFAULT 0,
  furniture TEXT NOT NULL DEFAULT 'any',
  keywords TEXT NOT NULL DEFAULT '[]',
  exclude_keywords TEXT NOT NULL DEFAULT '[]',
  sources TEXT NOT NULL DEFAULT '[]',
  enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS seen_listings (
  source TEXT NOT NULL,
  external_id TEXT NOT NULL,
  first_seen_at TEXT NOT NULL,
  PRIMARY KEY (source, external_id)
);

CREATE TABLE IF NOT EXISTS user_sent (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source TEXT NOT NULL,
  external_id TEXT NOT NULL,
  sent_at TEXT NOT NULL,
  PRIMARY KEY (user_id, source, external_id)
);

CREATE INDEX IF NOT EXISTS idx_users_active ON users(active);
CREATE INDEX IF NOT EXISTS idx_filters_enabled ON filters(enabled);
`)
	return err
}

func (s *Store) UpsertUser(telegramID, chatID int64) (*model.User, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`
INSERT INTO users (telegram_id, chat_id, active, created_at)
VALUES (?, ?, 1, ?)
ON CONFLICT(telegram_id) DO UPDATE SET chat_id = excluded.chat_id
`, telegramID, chatID, now)
	if err != nil {
		return nil, err
	}

	var id int64
	err = s.db.QueryRow(`SELECT id FROM users WHERE telegram_id = ?`, telegramID).Scan(&id)
	if err != nil {
		return nil, err
	}

	u := &model.User{ID: id, TelegramID: telegramID, ChatID: chatID, Active: true}
	var created string
	var active int
	err = s.db.QueryRow(`SELECT active, created_at FROM users WHERE id = ?`, id).Scan(&active, &created)
	if err != nil {
		return nil, err
	}
	u.Active = active == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)

	var n int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM filters WHERE user_id = ?`, id).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		if err := s.SaveFilter(model.DefaultFilter(id)); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (s *Store) GetUserByTelegramID(telegramID int64) (*model.User, error) {
	u := &model.User{}
	var active int
	var created string
	err := s.db.QueryRow(`
SELECT id, telegram_id, chat_id, active, created_at FROM users WHERE telegram_id = ?
`, telegramID).Scan(&u.ID, &u.TelegramID, &u.ChatID, &active, &created)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Active = active == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return u, nil
}

func (s *Store) SetUserActive(userID int64, active bool) error {
	v := 0
	if active {
		v = 1
	}
	_, err := s.db.Exec(`UPDATE users SET active = ? WHERE id = ?`, v, userID)
	return err
}

func (s *Store) SaveFilter(f model.Filter) error {
	rooms, _ := json.Marshal(f.Rooms)
	districts, _ := json.Marshal(nullSlice(f.Districts))
	metro, _ := json.Marshal(nullSlice(f.Metro))
	keywords, _ := json.Marshal(nullSlice(f.Keywords))
	exclude, _ := json.Marshal(nullSlice(f.ExcludeKeywords))
	sources, _ := json.Marshal(nullSlice(f.Sources))
	furn := string(f.Furniture)
	if furn == "" {
		furn = string(model.FurnitureAny)
	}
	owner, enabled := 0, 0
	if f.OwnerOnly {
		owner = 1
	}
	if f.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(`
INSERT INTO filters (
  user_id, rooms, price_min, price_max, districts, metro, owner_only,
  furniture, keywords, exclude_keywords, sources, enabled
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET
  rooms = excluded.rooms,
  price_min = excluded.price_min,
  price_max = excluded.price_max,
  districts = excluded.districts,
  metro = excluded.metro,
  owner_only = excluded.owner_only,
  furniture = excluded.furniture,
  keywords = excluded.keywords,
  exclude_keywords = excluded.exclude_keywords,
  sources = excluded.sources,
  enabled = excluded.enabled
`, f.UserID, string(rooms), f.PriceMin, f.PriceMax, string(districts), string(metro),
		owner, furn, string(keywords), string(exclude), string(sources), enabled)
	return err
}

func nullSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *Store) GetFilter(userID int64) (*model.Filter, error) {
	f := &model.Filter{UserID: userID}
	var rooms, districts, metro, keywords, exclude, sources, furniture string
	var owner, enabled int
	err := s.db.QueryRow(`
SELECT rooms, price_min, price_max, districts, metro, owner_only, furniture,
       keywords, exclude_keywords, sources, enabled
FROM filters WHERE user_id = ?
`, userID).Scan(&rooms, &f.PriceMin, &f.PriceMax, &districts, &metro, &owner,
		&furniture, &keywords, &exclude, &sources, &enabled)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(rooms), &f.Rooms)
	_ = json.Unmarshal([]byte(districts), &f.Districts)
	_ = json.Unmarshal([]byte(metro), &f.Metro)
	_ = json.Unmarshal([]byte(keywords), &f.Keywords)
	_ = json.Unmarshal([]byte(exclude), &f.ExcludeKeywords)
	_ = json.Unmarshal([]byte(sources), &f.Sources)
	f.OwnerOnly = owner == 1
	f.Enabled = enabled == 1
	f.Furniture = model.FurniturePreference(furniture)
	return f, nil
}

type ActiveUserFilter struct {
	User   model.User
	Filter model.Filter
}

func (s *Store) ListActiveUserFilters() ([]ActiveUserFilter, error) {
	rows, err := s.db.Query(`
SELECT u.id, u.telegram_id, u.chat_id, u.active, u.created_at,
       f.rooms, f.price_min, f.price_max, f.districts, f.metro, f.owner_only,
       f.furniture, f.keywords, f.exclude_keywords, f.sources, f.enabled
FROM users u
JOIN filters f ON f.user_id = u.id
WHERE u.active = 1 AND f.enabled = 1
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ActiveUserFilter
	for rows.Next() {
		var a ActiveUserFilter
		var active, owner, enabled int
		var created, rooms, districts, metro, keywords, exclude, sources, furniture string
		if err := rows.Scan(
			&a.User.ID, &a.User.TelegramID, &a.User.ChatID, &active, &created,
			&rooms, &a.Filter.PriceMin, &a.Filter.PriceMax, &districts, &metro, &owner,
			&furniture, &keywords, &exclude, &sources, &enabled,
		); err != nil {
			return nil, err
		}
		a.User.Active = active == 1
		a.User.CreatedAt, _ = time.Parse(time.RFC3339, created)
		a.Filter.UserID = a.User.ID
		_ = json.Unmarshal([]byte(rooms), &a.Filter.Rooms)
		_ = json.Unmarshal([]byte(districts), &a.Filter.Districts)
		_ = json.Unmarshal([]byte(metro), &a.Filter.Metro)
		_ = json.Unmarshal([]byte(keywords), &a.Filter.Keywords)
		_ = json.Unmarshal([]byte(exclude), &a.Filter.ExcludeKeywords)
		_ = json.Unmarshal([]byte(sources), &a.Filter.Sources)
		a.Filter.OwnerOnly = owner == 1
		a.Filter.Enabled = enabled == 1
		a.Filter.Furniture = model.FurniturePreference(furniture)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) MarkSeen(source, externalID string) (bool, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
INSERT OR IGNORE INTO seen_listings (source, external_id, first_seen_at)
VALUES (?, ?, ?)
`, source, externalID, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) MarkSeenBatch(listings []model.Listing) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`
INSERT OR IGNORE INTO seen_listings (source, external_id, first_seen_at) VALUES (?, ?, ?)
`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, l := range listings {
		if _, err := stmt.Exec(l.Source, l.ExternalID, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) WasSent(userID int64, source, externalID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`
SELECT COUNT(1) FROM user_sent WHERE user_id = ? AND source = ? AND external_id = ?
`, userID, source, externalID).Scan(&n)
	return n > 0, err
}

func (s *Store) MarkSent(userID int64, source, externalID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`
INSERT OR IGNORE INTO user_sent (user_id, source, external_id, sent_at)
VALUES (?, ?, ?, ?)
`, userID, source, externalID, now)
	return err
}

func (s *Store) IsSeen(source, externalID string) (bool, error) {
	var n int
	err := s.db.QueryRow(`
SELECT COUNT(1) FROM seen_listings WHERE source = ? AND external_id = ?
`, source, externalID).Scan(&n)
	return n > 0, err
}

func FormatRooms(rooms []int) string {
	if len(rooms) == 0 {
		return "любые"
	}
	parts := make([]string, len(rooms))
	for i, r := range rooms {
		parts[i] = fmt.Sprintf("%d", r)
	}
	return strings.Join(parts, ", ")
}
