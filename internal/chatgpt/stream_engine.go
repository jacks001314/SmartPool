package chatgpt

import (
	"context"
	"encoding/json"

	"github.com/syntropy/model-gateway/internal/providerengine"
)

func (e *Engine) ResponsesStream(ctx context.Context, cred providerengine.Credential, body json.RawMessage, publicModelID string) (*providerengine.Stream, error) {
	parsed, err := e.credential(cred)
	if err != nil {
		return nil, err
	}
	prepared, err := PrepareResponses(body, cred.Model)
	if err != nil {
		return nil, invalidRequest()
	}
	response, err := e.client.PostResponses(ctx, parsed, prepared)
	if err != nil {
		return nil, mapHTTPError(err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		defer response.Body.Close()
		return nil, mapHTTPError(responseError(response))
	}
	source := ReadStream(response.Body)
	out := make(chan providerengine.StreamEvent, 8)
	go func() {
		defer close(out)
		for event := range source.Events {
			out <- providerengine.StreamEvent{Name: event.Name, Data: event.Data}
		}
	}()
	return &providerengine.Stream{
		Events: out,
		Usage: func() providerengine.Usage {
			usage := source.Usage()
			return providerengine.Usage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, Source: "provider"}
		},
		Err:   source.Err,
		Close: source.Close,
	}, nil
}
