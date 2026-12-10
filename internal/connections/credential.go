package connections

import (
	"strings"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/credentials"
)

func resolveCreateCredential(input CreateInput) (string, string, error) {
	if strings.TrimSpace(input.ChatGPTCredentials) != "" {
		if strings.ToLower(strings.TrimSpace(input.Provider)) != chatgpt.AuthKind {
			return "", "", apperr.WithParam(400, "invalid_provider", "ChatGPT credentials can only be used with the chatgpt provider.", "provider")
		}
		secret := strings.TrimSpace(input.ChatGPTCredentials)
		if _, err := chatgpt.ParseCredentials(secret); err != nil {
			return "", "", apperr.WithParam(400, "invalid_chatgpt_credentials", "The ChatGPT account credentials are invalid.", "api_key")
		}
		return chatgpt.AuthKind, secret, nil
	}
	if strings.EqualFold(strings.TrimSpace(input.Provider), chatgpt.AuthKind) {
		return "", "", apperr.WithParam(400, "chatgpt_credentials_required", "Start ChatGPT account authorization to connect this provider.", "api_key")
	}
	if err := credentials.ValidateSecret(input.APIKey); err != nil {
		return "", "", apperr.WithParam(400, "invalid_api_key", "Enter a valid provider API key.", "api_key")
	}
	return "api_key", input.APIKey, nil
}
