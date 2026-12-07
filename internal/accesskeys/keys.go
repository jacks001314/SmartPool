package accesskeys

import (
	"encoding/base64"
	"errors"
	"strings"

	"github.com/syntropy/model-gateway/internal/secure"
)

const SecretPrefixValue = "sk_syn_live_"

var ErrInvalidFormat = errors.New("invalid access key format")

type Generated struct {
	Secret string
	Prefix string
	Last4  string
	Hash   []byte
}

func Generate(hmacSecret []byte) (Generated, error) {
	random, err := secure.RandomBytes(32)
	if err != nil {
		return Generated{}, err
	}
	secret := SecretPrefixValue + base64.RawURLEncoding.EncodeToString(random)
	return Generated{
		Secret: secret,
		Prefix: secure.SecretPrefix(secret, 18),
		Last4:  secure.SecretLast4(secret),
		Hash:   secure.HMAC(hmacSecret, []byte(secret)),
	}, nil
}

func Hash(hmacSecret []byte, secret string) ([]byte, error) {
	if err := ValidateFormat(secret); err != nil {
		return nil, err
	}
	return secure.HMAC(hmacSecret, []byte(secret)), nil
}

func ValidateFormat(secret string) error {
	secret = strings.TrimSpace(secret)
	if !strings.HasPrefix(secret, SecretPrefixValue) {
		return ErrInvalidFormat
	}
	encoded := strings.TrimPrefix(secret, SecretPrefixValue)
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != 32 {
		return ErrInvalidFormat
	}
	return nil
}

func Mask(prefix, last4 string) string {
	if prefix == "" {
		return "••••" + last4
	}
	return prefix + "••••" + last4
}
