package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DeviceCodeEndpoint  = "https://auth.openai.com/api/accounts/deviceauth/usercode"
	DeviceTokenEndpoint = "https://auth.openai.com/api/accounts/deviceauth/token"
	DeviceVerifyURL     = "https://auth.openai.com/codex/device"
	deviceRedirectURI   = "https://auth.openai.com/deviceauth/callback"
)

var ErrAuthorizationPending = errors.New("chatgpt authorization is still pending")
var ErrRegionNotSupported = errors.New("chatgpt is unavailable in this country or region")

type DeviceCode struct {
	DeviceAuthID string
	UserCode     string
	Interval     time.Duration
	ExpiresAt    time.Time
}

func StartDevice(ctx context.Context, config OAuthConfig) (*DeviceCode, error) {
	config = config.normalized()
	body, _ := json.Marshal(map[string]string{"client_id": config.ClientID})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.DeviceCode, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := config.HTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, classifyDeviceError(response)
	}
	var payload struct {
		DeviceAuthID string          `json:"device_auth_id"`
		UserCode     string          `json:"user_code"`
		UserCodeAlt  string          `json:"usercode"`
		Interval     json.RawMessage `json:"interval"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.UserCode == "" {
		payload.UserCode = payload.UserCodeAlt
	}
	if payload.DeviceAuthID == "" || payload.UserCode == "" {
		return nil, errors.New("chatgpt device response is missing fields")
	}
	interval := 5 * time.Second
	if seconds, ok := parseDeviceInterval(payload.Interval); ok && seconds > 0 {
		interval = seconds
	}
	return &DeviceCode{
		DeviceAuthID: payload.DeviceAuthID, UserCode: payload.UserCode,
		Interval: interval, ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
	}, nil
}

func PollDevice(ctx context.Context, config OAuthConfig, device *DeviceCode) (Credentials, error) {
	config = config.normalized()
	body, _ := json.Marshal(map[string]string{
		"device_auth_id": device.DeviceAuthID,
		"user_code":      device.UserCode,
	})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.DeviceToken, bytes.NewReader(body))
	if err != nil {
		return Credentials{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := config.HTTPClient.Do(request)
	if err != nil {
		return Credentials{}, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusNotFound {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if isUnsupportedRegion(body) {
			return Credentials{}, ErrRegionNotSupported
		}
		return Credentials{}, ErrAuthorizationPending
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return Credentials{}, responseError(response)
	}
	var payload struct {
		AuthorizationCode string `json:"authorization_code"`
		CodeVerifier      string `json:"code_verifier"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload); err != nil {
		return Credentials{}, err
	}
	if strings.TrimSpace(payload.AuthorizationCode) == "" || strings.TrimSpace(payload.CodeVerifier) == "" {
		return Credentials{}, ErrAuthorizationPending
	}
	exchangeConfig := config
	exchangeConfig.RedirectURI = config.DeviceRedirectURI
	return ExchangeCode(ctx, exchangeConfig, payload.AuthorizationCode, payload.CodeVerifier)
}

func parseDeviceInterval(raw json.RawMessage) (time.Duration, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var seconds float64
	if json.Unmarshal(raw, &seconds) == nil {
		return time.Duration(seconds * float64(time.Second)), true
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return time.Duration(value * float64(time.Second)), err == nil
	}
	return 0, false
}

func ParseDeviceCallbackParams(values url.Values) (code, state string) {
	return strings.TrimSpace(values.Get("code")), strings.TrimSpace(values.Get("state"))
}

func DeviceVerifyLink() string {
	return DeviceVerifyURL
}

func deviceError(status int, body string) error {
	return fmt.Errorf("chatgpt device endpoint returned %d: %s", status, body)
}

func classifyDeviceError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if isUnsupportedRegion(body) {
		return ErrRegionNotSupported
	}
	return &HTTPError{Status: response.StatusCode, Body: string(body)}
}

func isUnsupportedRegion(body []byte) bool {
	return bytes.Contains(body, []byte("unsupported_country_region_territory"))
}
