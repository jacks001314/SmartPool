package credentials

import (
	"errors"
	"fmt"
	"strings"

	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
)

type Service struct {
	keyring *secure.Keyring
}

func New(keyring *secure.Keyring) *Service {
	return &Service{keyring: keyring}
}

func (s *Service) Encrypt(tenantID, connectionID, provider, secret string) (ciphertext, nonce []byte, version int, err error) {
	secret = strings.TrimSpace(secret)
	if err := ValidateSecret(secret); err != nil {
		return nil, nil, 0, err
	}
	aad := AAD(tenantID, connectionID, provider, s.keyring.Version())
	return s.keyring.Encrypt([]byte(secret), aad)
}

func (s *Service) Decrypt(connection store.ProviderConnection) (string, error) {
	if len(connection.EncryptedSecret) == 0 || len(connection.SecretNonce) == 0 {
		return "", errors.New("connection has no credential")
	}
	aad := AAD(connection.TenantID, connection.ID, connection.Provider, connection.EncryptionKeyVersion)
	plain, err := s.keyring.Decrypt(connection.EncryptedSecret, connection.SecretNonce, aad, connection.EncryptionKeyVersion)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func AAD(tenantID, connectionID, provider string, version int) []byte {
	return []byte(fmt.Sprintf("syntropy-credential|tenant=%s|connection=%s|provider=%s|version=%d", tenantID, connectionID, provider, version))
}

func ValidateSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	if len(secret) < 8 {
		return errors.New("provider API key is too short")
	}
	if len(secret) > 4096 {
		return errors.New("provider API key is too long")
	}
	if strings.ContainsAny(secret, "\r\n\x00") {
		return errors.New("provider API key contains invalid characters")
	}
	return nil
}

func MaskPrefix(secret string) string {
	return secure.SecretPrefix(strings.TrimSpace(secret), 6)
}
