package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"eat-together/backend/internal/domain"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("session not found")

type Store struct{ db *sql.DB }

func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func ownerHash(owner string) string {
	h := sha256.Sum256([]byte(owner))
	return hex.EncodeToString(h[:])
}

func Open(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;`); err != nil {
		db.Close()
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY, owner_hash TEXT NOT NULL, version INTEGER NOT NULL, state_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS plans (
  id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id), version INTEGER NOT NULL, plan_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
  id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id), execution_id TEXT NOT NULL,
  sequence INTEGER NOT NULL, event_type TEXT NOT NULL, restaurant_id TEXT, event_json TEXT NOT NULL,
  UNIQUE(execution_id, sequence)
);
CREATE UNIQUE INDEX IF NOT EXISTS single_release ON events(execution_id, restaurant_id) WHERE event_type='LegReleased';`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = ensureUpdatedAt(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func ensureUpdatedAt(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(sessions)")
	if err != nil {
		return err
	}
	defer rows.Close()
	hasCol := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "updated_at" {
			hasCol = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasCol {
		if _, err := db.Exec("ALTER TABLE sessions ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Create(ctx context.Context, owner string) (domain.Session, error) {
	session := domain.Session{ID: ID(), Version: 1, Baskets: []domain.Basket{}, Events: []domain.Event{}, Limits: domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5}}
	data, err := encode(session)
	if err != nil {
		return session, err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO sessions(id,owner_hash,version,state_json,updated_at) VALUES(?,?,?,?,?)", session.ID, ownerHash(owner), session.Version, data, time.Now().Unix())
	return session, err
}

func (s *Store) PruneExpired(ctx context.Context, maxAge time.Duration) (int64, error) {
	if maxAge <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-maxAge).Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Remove dependent rows first to satisfy foreign key constraints.
	if _, err := tx.ExecContext(ctx, "DELETE FROM events WHERE session_id IN (SELECT id FROM sessions WHERE updated_at > 0 AND updated_at < ?)", cutoff); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM plans WHERE session_id IN (SELECT id FROM sessions WHERE updated_at > 0 AND updated_at < ?)", cutoff); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE updated_at > 0 AND updated_at < ?", cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, tx.Commit()
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func load(ctx context.Context, q querier, id, owner string) (domain.Session, error) {
	var session domain.Session
	var data string
	err := q.QueryRowContext(ctx, "SELECT state_json FROM sessions WHERE id=? AND owner_hash=?", id, ownerHash(owner)).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return session, ErrNotFound
	}
	if err != nil {
		return session, err
	}
	if err = json.Unmarshal([]byte(data), &session); err != nil {
		return session, err
	}
	session.Events = []domain.Event{}
	rows, err := q.QueryContext(ctx, "SELECT event_json FROM events WHERE session_id=? ORDER BY sequence", id)
	if err != nil {
		return session, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var event domain.Event
		if err = rows.Scan(&raw); err != nil {
			return session, err
		}
		if err = json.Unmarshal([]byte(raw), &event); err != nil {
			return session, err
		}
		session.Events = append(session.Events, event)
	}
	return session, rows.Err()
}

func (s *Store) ExistsForOwner(ctx context.Context, id, owner string) error {
	var found int
	err := s.db.QueryRowContext(ctx, "SELECT 1 FROM sessions WHERE id=? AND owner_hash=?", id, ownerHash(owner)).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Store) Count(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions").Scan(&n)
	return n, err
}

func (s *Store) Get(ctx context.Context, id, owner string) (domain.Session, error) {
	// A single read transaction provides a consistent state and event snapshot.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return domain.Session{}, err
	}
	defer tx.Rollback()
	v, err := load(ctx, tx, id, owner)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

func encode(session domain.Session) ([]byte, error) {
	session.Events = nil
	return json.Marshal(session)
}

func (s *Store) Update(ctx context.Context, id, owner string, apply func(*domain.Session) error) (domain.Session, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Session{}, err
	}
	defer tx.Rollback()
	v, err := load(ctx, tx, id, owner)
	if err != nil {
		return v, err
	}
	previousVersion := v.Version
	eventCount := len(v.Events)
	oldPlanID := ""
	if v.Plan != nil {
		oldPlanID = v.Plan.ID
	}
	if err = apply(&v); err != nil {
		return v, err
	}
	if v.Plan != nil && v.Plan.ID != oldPlanID {
		plan, err := json.Marshal(v.Plan)
		if err != nil {
			return v, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO plans(id,session_id,version,plan_json) VALUES(?,?,?,?)", v.Plan.ID, id, v.Plan.Version, plan); err != nil {
			return v, err
		}
	}
	for _, event := range v.Events[eventCount:] {
		raw, err := json.Marshal(event)
		if err != nil {
			return v, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO events(id,session_id,execution_id,sequence,event_type,restaurant_id,event_json) VALUES(?,?,?,?,?,?,?)", event.ID, id, event.ExecutionID, event.Sequence, event.Type, event.RestaurantID, raw); err != nil {
			return v, err
		}
	}
	data, err := encode(v)
	if err != nil {
		return v, err
	}
	result, err := tx.ExecContext(ctx, "UPDATE sessions SET version=?,state_json=?,updated_at=? WHERE id=? AND owner_hash=? AND version=?", v.Version, data, time.Now().Unix(), id, ownerHash(owner), previousVersion)
	if err != nil {
		return v, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return v, fmt.Errorf("concurrent session update")
	}
	return v, tx.Commit()
}
