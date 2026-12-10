package connections

import (
	"context"
	"time"

	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Service) prepareCredential(ctx context.Context, connection store.ProviderConnection, raw string) (string, error) {
	if connection.AuthKind != chatgpt.AuthKind {
		return raw, nil
	}
	parsed, err := chatgpt.ParseCredentials(raw)
	if err != nil {
		return "", chatGPTReauthError()
	}
	if !parsed.ExpiredSoon(time.Now().UTC(), 5*time.Minute) {
		return raw, nil
	}
	return s.refreshCredential(ctx, connection, raw)
}
