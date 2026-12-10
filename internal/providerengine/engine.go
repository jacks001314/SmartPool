package providerengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

type Credential struct {
	TenantID     string
	ConnectionID string
	Provider     string
	AuthKind     string
	BaseURL      string
	Model        string
	APIKey       string
	RequestID    string
}

type Usage struct {
	InputTokens       int64  `json:"input_tokens"`
	CachedInputTokens int64  `json:"cached_input_tokens"`
	OutputTokens      int64  `json:"output_tokens"`
	Source            string `json:"source"`
}

type Result struct {
	Body  json.RawMessage
	Usage Usage
}

type StreamEvent struct {
	Name string
	Data []byte
}

type Stream struct {
	Events <-chan StreamEvent
	Usage  func() Usage
	Err    func() error
	Close  func()
}

type BaseURLProvider interface {
	BaseURL(string) (string, error)
}

type HealthChecker interface {
	CheckReady(context.Context) error
}

type Engine interface {
	Validate(context.Context, Credential) error
	Models(context.Context, Credential) ([]string, error)
	Responses(context.Context, Credential, json.RawMessage, string) (*Result, error)
	ResponsesStream(context.Context, Credential, json.RawMessage, string) (*Stream, error)
}

type Error struct {
	Status    int
	Code      string
	Message   string
	Param     string
	Retryable bool
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func As(err error) *Error {
	var target *Error
	if errors.As(err, &target) {
		return target
	}
	return nil
}
