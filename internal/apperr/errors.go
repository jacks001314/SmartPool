package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Param   string `json:"param,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func WithParam(status int, code, message, param string) *Error {
	return &Error{Status: status, Code: code, Message: message, Param: param}
}

func As(err error) *Error {
	var target *Error
	if errors.As(err, &target) {
		return target
	}
	return nil
}

var (
	ErrAuthenticationRequired = New(http.StatusUnauthorized, "authentication_required", "Sign in to continue.")
	ErrInvalidCredentials     = New(http.StatusUnauthorized, "invalid_credentials", "The email or password is incorrect.")
	ErrEmailNotVerified       = New(http.StatusForbidden, "email_not_verified", "Verify your email before signing in.")
	ErrUserSuspended          = New(http.StatusForbidden, "user_suspended", "This account is suspended.")
	ErrCSRF                   = New(http.StatusForbidden, "csrf_failed", "The request could not be verified.")
	ErrNotFound               = New(http.StatusNotFound, "not_found", "The requested resource was not found.")
	ErrInvalidRequest         = New(http.StatusBadRequest, "invalid_request", "The request is invalid.")
	ErrRateLimited            = New(http.StatusTooManyRequests, "rate_limit_exceeded", "Too many attempts. Try again later.")
	ErrTemporarilyUnavailable = New(http.StatusServiceUnavailable, "temporarily_unavailable", "The service is temporarily unavailable.")
	ErrInternal               = New(http.StatusInternalServerError, "internal_error", "An internal error occurred.")
)
