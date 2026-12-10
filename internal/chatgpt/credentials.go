package chatgpt

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	AuthKind       = "chatgpt"
	DefaultBaseURL = "https://chatgpt.com/backend-api"
)

type Credentials struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	IDToken      string    `json:"id_token,omitempty"`
	AccountID    string    `json:"account_id,omitempty"`
	Email        string    `json:"email,omitempty"`
	Plan         string    `json:"plan,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	SessionID    string    `json:"-"`
}

func ParseCredentials(raw string) (Credentials, error) {
	var value Credentials
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return Credentials{}, err
	}
	if strings.TrimSpace(value.AccessToken) == "" {
		return Credentials{}, errors.New("chatgpt credential has no access token")
	}
	return value, nil
}

func (c Credentials) Encode() (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (c Credentials) ExpiredSoon(now time.Time, margin time.Duration) bool {
	if c.AccessToken == "" {
		return true
	}
	if c.ExpiresAt.IsZero() {
		return false
	}
	return !c.ExpiresAt.After(now.Add(margin))
}

type Identity struct {
	Email     string
	AccountID string
	Plan      string
	PlanRaw   string
	UserID    string
}

func IdentityFromIDToken(raw string) (Identity, error) {
	claims, err := jwtClaims(raw)
	if err != nil {
		return Identity{}, err
	}
	return identityFromClaims(claims), nil
}

func IdentityFromAccessToken(raw string) (Identity, error) {
	claims, err := jwtClaims(raw)
	if err != nil {
		return Identity{}, err
	}
	return identityFromClaims(claims), nil
}

func identityFromClaims(claims map[string]any) Identity {
	identity := Identity{Email: claimString(claims, "email")}
	if identity.Email == "" {
		if profile, ok := claims["https://api.openai.com/profile"].(map[string]any); ok {
			identity.Email = claimString(profile, "email")
		}
	}
	auth, _ := claims["https://api.openai.com/auth"].(map[string]any)
	if auth == nil {
		auth, _ = claims["auth"].(map[string]any)
	}
	if auth != nil {
		identity.AccountID = claimString(auth, "chatgpt_account_id")
		identity.PlanRaw = claimString(auth, "chatgpt_plan_type")
		identity.Plan = planName(identity.PlanRaw)
		identity.UserID = claimString(auth, "chatgpt_user_id")
		if identity.UserID == "" {
			identity.UserID = claimString(auth, "user_id")
		}
	}
	return identity
}

func planName(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + strings.ToLower(value[1:])
}

func claimString(claims map[string]any, key string) string {
	value, _ := claims[key].(string)
	return strings.TrimSpace(value)
}

func ExpiresFromJWT(raw string, fallback time.Time) time.Time {
	claims, err := jwtClaims(raw)
	if err != nil {
		return fallback
	}
	switch exp := claims["exp"].(type) {
	case float64:
		if exp > 0 {
			return time.Unix(int64(exp), 0).UTC()
		}
	case json.Number:
		value, err := exp.Int64()
		if err == nil && value > 0 {
			return time.Unix(value, 0).UTC()
		}
	}
	return fallback
}

func jwtClaims(raw string) (map[string]any, error) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func (c Credentials) String() string {
	return fmt.Sprintf("chatgpt account %s (%s)", c.AccountID, c.Plan)
}
