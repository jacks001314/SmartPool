package chatgpt

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
)

type StreamEvent struct {
	Name string
	Data json.RawMessage
}

type StreamResult struct {
	Events <-chan StreamEvent
	Usage  func() Usage
	Err    func() error
	Close  func()
}

type Usage struct {
	InputTokens  int64
	OutputTokens int64
}

type eventEnvelope struct {
	Type     string          `json:"type"`
	Response json.RawMessage `json:"response"`
	Usage    *struct {
		InputTokens  int64 `json:"input_tokens"`
		OutputTokens int64 `json:"output_tokens"`
	} `json:"usage"`
}

func ReadStream(source io.ReadCloser) *StreamResult {
	events := make(chan StreamEvent, 8)
	var mu sync.Mutex
	var usage Usage
	var streamErr error

	go func() {
		defer source.Close()
		defer close(events)
		scanner := bufio.NewScanner(source)
		scanner.Buffer(make([]byte, 64*1024), 8<<20)
		eventName := ""
		var data bytes.Buffer
		flush := func() bool {
			if data.Len() == 0 {
				eventName = ""
				return true
			}
			payload := append([]byte(nil), data.Bytes()...)
			data.Reset()
			name := eventName
			eventName = ""
			var envelope eventEnvelope
			if json.Unmarshal(payload, &envelope) == nil {
				if envelope.Type != "" && name == "" {
					name = envelope.Type
				}
				if envelope.Usage != nil {
					mu.Lock()
					usage.InputTokens = envelope.Usage.InputTokens
					usage.OutputTokens = envelope.Usage.OutputTokens
					mu.Unlock()
				} else if len(envelope.Response) > 0 {
					var response struct {
						Usage *struct {
							InputTokens  int64 `json:"input_tokens"`
							OutputTokens int64 `json:"output_tokens"`
						} `json:"usage"`
					}
					if json.Unmarshal(envelope.Response, &response) == nil && response.Usage != nil {
						mu.Lock()
						usage.InputTokens = response.Usage.InputTokens
						usage.OutputTokens = response.Usage.OutputTokens
						mu.Unlock()
					}
				}
				if envelope.Type == "response.failed" || envelope.Type == "error" {
					mu.Lock()
					streamErr = errors.New("chatgpt stream reported an error")
					mu.Unlock()
				}
			}
			if name == "" {
				name = "message"
			}
			select {
			case events <- StreamEvent{Name: name, Data: payload}:
				return true
			default:
				events <- StreamEvent{Name: name, Data: payload}
				return true
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if !flush() {
					return
				}
				continue
			}
			if strings.HasPrefix(line, "event:") {
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				continue
			}
			if strings.HasPrefix(line, "data:") {
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if err := scanner.Err(); err != nil {
			mu.Lock()
			streamErr = err
			mu.Unlock()
		}
		flush()
	}()

	closeOnce := sync.Once{}
	return &StreamResult{
		Events: events,
		Usage: func() Usage {
			mu.Lock()
			defer mu.Unlock()
			return usage
		},
		Err: func() error {
			mu.Lock()
			defer mu.Unlock()
			return streamErr
		},
		Close: func() {
			closeOnce.Do(func() { _ = source.Close() })
		},
	}
}
