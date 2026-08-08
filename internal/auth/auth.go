package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/danmo-ai/danmo-hub/internal/store"
)

const PairingTTL = 10 * time.Minute

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service { return &Service{store: st} }

func (s *Service) IssuePairingCode(deviceID, secret string) (code string, expiresIn int, err error) {
	ok, err := s.store.AuthenticateDevice(deviceID, secret)
	if err != nil {
		return "", 0, err
	}
	if !ok {
		return "", 0, fmt.Errorf("unauthorized")
	}
	raw := make([]byte, 4)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, err
	}
	// 8 hex chars — short code for QR / typing
	code = hex.EncodeToString(raw)
	exp := time.Now().Add(PairingTTL)
	if err := s.store.SavePairingCode(code, deviceID, exp); err != nil {
		return "", 0, err
	}
	return code, int(PairingTTL.Seconds()), nil
}

func (s *Service) Exchange(code string) (token, deviceID string, err error) {
	deviceID, err = s.store.ConsumePairingCode(code)
	if err != nil {
		return "", "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(raw)
	if err := s.store.SaveToken(token, deviceID); err != nil {
		return "", "", err
	}
	return token, deviceID, nil
}

func (s *Service) Revoke(deviceID, secret string) error {
	ok, err := s.store.AuthenticateDevice(deviceID, secret)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("unauthorized")
	}
	return s.store.RevokeDeviceTokens(deviceID)
}

func (s *Service) DeviceForToken(token string) (string, bool, error) {
	return s.store.LookupToken(token)
}
