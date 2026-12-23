package bot

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
)

// User represents a Telegram user or bot account.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username,omitempty"`
}

// Chat represents a Telegram chat.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// Message represents an incoming or sent Telegram message.
type Message struct {
	MessageID int    `json:"message_id"`
	From      *User  `json:"from,omitempty"`
	Chat      Chat   `json:"chat"`
	Date      int64  `json:"date"`
	Text      string `json:"text,omitempty"`
}

// CallbackQuery represents an inline keyboard button press.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message,omitempty"`
	Data    string   `json:"data,omitempty"`
}

// Update represents one incoming Telegram Bot API update.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// InlineKeyboardButton represents one button inside an inline keyboard row.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
}

// InlineKeyboardMarkup defines a grid of inline buttons attached to a message.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// BotCommand defines one entry in Telegram's slash-command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// ResponseParameters contains extra error metadata such as 429 retry_after.
type ResponseParameters struct {
	RetryAfter int `json:"retry_after,omitzero"`
}

type apiResponse struct {
	OK          bool                `json:"ok"`
	Result      jsontext.Value      `json:"result,omitempty"`
	ErrorCode   int                 `json:"error_code,omitzero"`
	Description string              `json:"description,omitempty"`
	Parameters  *ResponseParameters `json:"parameters,omitempty"`
}

// APIError represents an unsuccessful response from the Telegram Bot API.
type APIError struct {
	StatusCode  int
	ErrorCode   int
	Description string
	RetryAfter  int
}

func (e *APIError) code() int {
	if e == nil {
		return 0
	}
	if e.ErrorCode != 0 {
		return e.ErrorCode
	}
	return e.StatusCode
}

func (e *APIError) Error() string {
	code := e.code()
	if e.RetryAfter > 0 {
		return fmt.Sprintf("telegram api error %d: %s (retry_after=%ds)", code, e.Description, e.RetryAfter)
	}
	return fmt.Sprintf("telegram api error %d: %s", code, e.Description)
}

// IsNotModified reports whether Telegram returned the benign "message is not modified" error.
func (e *APIError) IsNotModified() bool {
	return e != nil && strings.Contains(strings.ToLower(e.Description), "message is not modified")
}

// IsRateLimit reports whether the error is an HTTP 429 Too Many Requests response.
func (e *APIError) IsRateLimit() bool {
	return e != nil && (e.ErrorCode == 429 || e.StatusCode == 429)
}

// IsConflict reports whether another poller is already active with the same bot token (HTTP 409).
func (e *APIError) IsConflict() bool {
	return e != nil && (e.ErrorCode == 409 || e.StatusCode == 409)
}

// IsFatalAuth reports whether the bot token or endpoint is permanently unauthorized/invalid (401/403/404).
func (e *APIError) IsFatalAuth() bool {
	if e == nil {
		return false
	}
	c := e.code()
	return c == 401 || c == 403 || c == 404
}

// IsRetryable reports whether the API error is transient (429 or 5xx).
func (e *APIError) IsRetryable() bool {
	if e == nil {
		return false
	}
	return e.IsRateLimit() || e.StatusCode >= 500 || e.ErrorCode >= 500
}
