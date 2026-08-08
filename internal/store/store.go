package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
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

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS devices (
  device_id TEXT PRIMARY KEY,
  device_secret TEXT NOT NULL,
  app_version TEXT,
  created_at INTEGER NOT NULL,
  last_seen_at INTEGER
);
CREATE TABLE IF NOT EXISTS pairing_codes (
  code TEXT PRIMARY KEY,
  device_id TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
  token TEXT PRIMARY KEY,
  device_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  revoked INTEGER NOT NULL DEFAULT 0
);
`)
	return err
}

func (s *Store) UpsertDevice(deviceID, secret, appVersion string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`
INSERT INTO devices(device_id, device_secret, app_version, created_at, last_seen_at)
VALUES(?,?,?,?,?)
ON CONFLICT(device_id) DO UPDATE SET
  device_secret=excluded.device_secret,
  app_version=excluded.app_version,
  last_seen_at=excluded.last_seen_at
`, deviceID, secret, appVersion, now, now)
	return err
}

func (s *Store) AuthenticateDevice(deviceID, secret string) (bool, error) {
	var got string
	err := s.db.QueryRow(`SELECT device_secret FROM devices WHERE device_id=?`, deviceID).Scan(&got)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return got == secret, nil
}

// RegisterOrAuth: first connection creates device; later connections must match secret.
func (s *Store) RegisterOrAuth(deviceID, secret, appVersion string) error {
	var existing string
	err := s.db.QueryRow(`SELECT device_secret FROM devices WHERE device_id=?`, deviceID).Scan(&existing)
	if err == sql.ErrNoRows {
		return s.UpsertDevice(deviceID, secret, appVersion)
	}
	if err != nil {
		return err
	}
	if existing != secret {
		return fmt.Errorf("unauthorized")
	}
	_, err = s.db.Exec(`UPDATE devices SET app_version=?, last_seen_at=? WHERE device_id=?`,
		appVersion, time.Now().Unix(), deviceID)
	return err
}

func (s *Store) SavePairingCode(code, deviceID string, expiresAt time.Time) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO pairing_codes(code, device_id, expires_at) VALUES(?,?,?)`,
		code, deviceID, expiresAt.Unix())
	return err
}

func (s *Store) ConsumePairingCode(code string) (deviceID string, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var exp int64
	err = tx.QueryRow(`SELECT device_id, expires_at FROM pairing_codes WHERE code=?`, code).Scan(&deviceID, &exp)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("invalid_code")
	}
	if err != nil {
		return "", err
	}
	if time.Now().Unix() > exp {
		_, _ = tx.Exec(`DELETE FROM pairing_codes WHERE code=?`, code)
		_ = tx.Commit()
		return "", fmt.Errorf("expired_code")
	}
	if _, err := tx.Exec(`DELETE FROM pairing_codes WHERE code=?`, code); err != nil {
		return "", err
	}
	return deviceID, tx.Commit()
}

func (s *Store) SaveToken(token, deviceID string) error {
	_, err := s.db.Exec(`INSERT INTO tokens(token, device_id, created_at, revoked) VALUES(?,?,?,0)`,
		token, deviceID, time.Now().Unix())
	return err
}

func (s *Store) LookupToken(token string) (deviceID string, ok bool, err error) {
	var revoked int
	err = s.db.QueryRow(`SELECT device_id, revoked FROM tokens WHERE token=?`, token).Scan(&deviceID, &revoked)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if revoked != 0 {
		return "", false, nil
	}
	return deviceID, true, nil
}

func (s *Store) RevokeDeviceTokens(deviceID string) error {
	_, err := s.db.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, deviceID)
	return err
}
