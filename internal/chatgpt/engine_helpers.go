package chatgpt

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/syntropy/model-gateway/internal/providerengine"
)

func reauthError() error {
	return &providerengine.Error{Status: 409, Code: "chatgpt_reauth_required", Message: "The ChatGPT account needs to be reauthorized."}
}

func invalidRequest() error {
	return &providerengine.Error{Status: 400, Code: "invalid_request", Message: "The request body is invalid."}
}

func upstreamError() error {
	return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The ChatGPT upstream request failed.", Retryable: true}
}

func mapHTTPError(err error) error {
	var response *HTTPError
	if errors.As(err, &response) {
		switch response.Status {
		case http.StatusUnauthorized:
			return &providerengine.Error{Status: 401, Code: "chatgpt_unauthorized", Message: "The ChatGPT access token was rejected."}
		case http.StatusForbidden:
			return reauthError()
		case http.StatusTooManyRequests:
			return &providerengine.Error{Status: 429, Code: "provider_rate_limited", Message: "The ChatGPT account is rate limited.", Retryable: true}
		}
		return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The ChatGPT upstream request failed.", Retryable: response.Status >= 500}
	}
	return upstreamError()
}

func collectCompletion(data []byte, publicModelID string) ([]byte, Usage, error) {
	source := ReadStream(nopCloser(bytes.NewReader(data)))
	var final []byte
	for event := range source.Events {
		var envelope struct {
			Response json.RawMessage `json:"response"`
		}
		if json.Unmarshal(event.Data, &envelope) == nil && len(envelope.Response) > 0 {
			final = append([]byte(nil), envelope.Response...)
		}
	}
	usage := source.Usage()
	if err := source.Err(); err != nil {
		return nil, usage, err
	}
	if len(final) == 0 {
		final = append([]byte(nil), data...)
	}
	if publicModelID != "" {
		final = replaceModel(final, publicModelID)
	}
	return final, usage, nil
}

func replaceModel(data []byte, model string) []byte {
	var value map[string]any
	if json.Unmarshal(data, &value) != nil {
		return data
	}
	value["model"] = model
	encoded, err := json.Marshal(value)
	if err != nil {
		return data
	}
	return encoded
}
