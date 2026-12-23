package bot

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

func redactProxyURL(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Redacted()
	}
	if schemeIdx := strings.Index(raw, "://"); schemeIdx >= 0 {
		rest := raw[schemeIdx+3:]
		if atIdx := strings.IndexByte(rest, '@'); atIdx >= 0 {
			slashIdx := strings.IndexByte(rest, '/')
			if slashIdx < 0 || atIdx < slashIdx {
				return raw[:schemeIdx+3] + "[REDACTED]@" + rest[atIdx+1:]
			}
		}
	}
	return raw
}

const (
	// MaxMessageRunes is Telegram's UTF-16/character safety limit for text messages.
	MaxMessageRunes = 4096
	// MaxCallbackDataBytes is Telegram's strict byte limit for inline button callback_data.
	MaxCallbackDataBytes = 64

	defaultRetryInitial  = time.Second
	defaultRetryMax      = 30 * time.Second
	defaultMaxRetryAfter = 15 * time.Second
)

// Client is a zero-dependency HTTP client for the Telegram Bot API.
type Client struct {
	baseURL       string
	token         string
	httpClient    *http.Client
	pollClient    *http.Client
	retryInitial  time.Duration
	retryMax      time.Duration
	maxRetryAfter time.Duration
	maxRetries    int
}

// NewClient constructs a Telegram Bot API client using net/http with HTTP/HTTPS and pure-Go SOCKS5 proxy support.
func NewClient(baseURL, token, proxyURL string, pollTimeoutSec int) (*Client, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("telegram bot token is empty")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.telegram.org"
	}
	if pollTimeoutSec < 1 {
		pollTimeoutSec = 30
	}

	baseTransport := http.DefaultTransport.(*http.Transport).Clone()
	baseTransport.Proxy = http.ProxyFromEnvironment

	if p := strings.TrimSpace(proxyURL); p != "" {
		safeProxy := redactProxyURL(p)
		parsedProxy, err := url.Parse(p)
		if err != nil {
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				return nil, fmt.Errorf("invalid proxy_url %q: %s", safeProxy, urlErr.Err)
			}
			return nil, fmt.Errorf("invalid proxy_url %q", safeProxy)
		}
		scheme := strings.ToLower(parsedProxy.Scheme)
		if parsedProxy.Hostname() == "" {
			return nil, fmt.Errorf("invalid proxy_url %q: host is required", safeProxy)
		}
		switch scheme {
		case "http", "https":
			baseTransport.Proxy = http.ProxyURL(parsedProxy)
		case "socks5", "socks5h":
			dialFn, err := newSOCKS5Dialer(parsedProxy)
			if err != nil {
				return nil, fmt.Errorf("invalid proxy_url %q: %w", safeProxy, err)
			}
			baseTransport.Proxy = nil
			baseTransport.DialContext = dialFn
		default:
			return nil, fmt.Errorf("invalid proxy_url %q: supported schemes are http://, https://, socks5://, socks5h://", safeProxy)
		}
	}

	// Disable keep-alives on long-polling transport so stale NAT/VPN/proxy sockets
	// do not trigger unexpected EOF errors during 30s getUpdates requests.
	pollTransport := baseTransport.Clone()
	pollTransport.DisableKeepAlives = true

	return &Client{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Transport: baseTransport,
			Timeout:   20 * time.Second,
		},
		pollClient: &http.Client{
			Transport: pollTransport,
			Timeout:   time.Duration(pollTimeoutSec+15) * time.Second,
		},
		retryInitial:  defaultRetryInitial,
		retryMax:      defaultRetryMax,
		maxRetryAfter: defaultMaxRetryAfter,
		maxRetries:    3,
	}, nil
}

func isTransientEOF(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (c *Client) endpoint(method string) string {
	return fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
}

// sanitizeErr strips the bot token from any transport/URL error before it can reach logs or stderr.
func (c *Client) sanitizeErr(err error) error {
	if err == nil || c.token == "" {
		return err
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		sanitized := *urlErr
		sanitized.URL = strings.ReplaceAll(sanitized.URL, c.token, "[REDACTED]")
		if sanitized.Err != nil && strings.Contains(sanitized.Err.Error(), c.token) {
			sanitized.Err = errors.New(strings.ReplaceAll(sanitized.Err.Error(), c.token, "[REDACTED]"))
		}
		return &sanitized
	}
	if strings.Contains(err.Error(), c.token) {
		return errors.New(strings.ReplaceAll(err.Error(), c.token, "[REDACTED]"))
	}
	return err
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) doRaw(ctx context.Context, hc *http.Client, method, contentType string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(body))
	if err != nil {
		return c.sanitizeErr(err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := hc.Do(req)
	if err != nil {
		return c.sanitizeErr(err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return c.sanitizeErr(err)
	}

	var env apiResponse
	if err := json.Unmarshal(rawBody, &env); err != nil {
		if resp.StatusCode >= 400 {
			return &APIError{
				StatusCode:  resp.StatusCode,
				Description: strings.ReplaceAll(strings.TrimSpace(string(rawBody)), c.token, "[REDACTED]"),
			}
		}
		return fmt.Errorf("decode telegram %s response: %w", method, err)
	}

	if !env.OK {
		apiErr := &APIError{
			StatusCode:  resp.StatusCode,
			ErrorCode:   env.ErrorCode,
			Description: strings.ReplaceAll(env.Description, c.token, "[REDACTED]"),
		}
		if env.Parameters != nil {
			apiErr.RetryAfter = env.Parameters.RetryAfter
		}
		return apiErr
	}

	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("decode telegram %s result: %w", method, err)
		}
	}
	return nil
}

func (c *Client) doOnce(ctx context.Context, hc *http.Client, method string, payload any, out any) error {
	body := []byte("{}")
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	return c.doRaw(ctx, hc, method, "application/json", body, out)
}

func (c *Client) retryAfterWait(retryAfterSec int) time.Duration {
	wait := time.Duration(retryAfterSec) * time.Second
	capWait := c.maxRetryAfter
	if capWait <= 0 {
		capWait = defaultMaxRetryAfter
	}
	if wait > capWait {
		wait = capWait
	}
	return wait
}

func (c *Client) retryLoop(ctx context.Context, attemptFn func() error) error {
	delay := c.retryInitial
	if delay <= 0 {
		delay = defaultRetryInitial
	}
	maxDelay := c.retryMax
	if maxDelay <= 0 {
		maxDelay = defaultRetryMax
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		err := attemptFn()
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}

		var apiErr *APIError
		if errors.As(err, &apiErr) {
			if !apiErr.IsRetryable() || attempt == c.maxRetries {
				return err
			}
			wait := delay
			if apiErr.RetryAfter > 0 {
				wait = c.retryAfterWait(apiErr.RetryAfter)
			}
			if sleepErr := sleepWithContext(ctx, wait); sleepErr != nil {
				return sleepErr
			}
			delay = min(maxDelay, delay*2)
			continue
		}

		var jsonSyntax *jsontext.SyntacticError
		var jsonType *json.SemanticError
		if errors.As(err, &jsonSyntax) || errors.As(err, &jsonType) || attempt == c.maxRetries {
			return err
		}
		if sleepErr := sleepWithContext(ctx, delay); sleepErr != nil {
			return sleepErr
		}
		delay = min(maxDelay, delay*2)
	}
	return lastErr
}

func (c *Client) call(ctx context.Context, method string, payload any, out any) error {
	return c.retryLoop(ctx, func() error {
		return c.doOnce(ctx, c.httpClient, method, payload, out)
	})
}

// GetMe verifies the bot token and returns the bot's identity.
func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	if err := c.call(ctx, "getMe", nil, &u); err != nil {
		return User{}, err
	}
	return u, nil
}

// GetUpdates performs one long-polling request for message and callback_query updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	req := struct {
		Offset         int64    `json:"offset,omitzero"`
		Timeout        int      `json:"timeout"`
		AllowedUpdates []string `json:"allowed_updates"`
	}{
		Offset:         offset,
		Timeout:        timeoutSec,
		AllowedUpdates: []string{"message", "callback_query"},
	}
	var updates []Update
	if err := c.doOnce(ctx, c.pollClient, "getUpdates", req, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// SendMessage sends an HTML-formatted message with an optional inline keyboard.
func (c *Client) SendMessage(ctx context.Context, chatID int64, htmlText string, kb *InlineKeyboardMarkup) (Message, error) {
	req := struct {
		ChatID                int64                 `json:"chat_id"`
		Text                  string                `json:"text"`
		ParseMode             string                `json:"parse_mode"`
		DisableWebPagePreview bool                  `json:"disable_web_page_preview"`
		ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
	}{
		ChatID:                chatID,
		Text:                  TruncateTelegramHTML(htmlText, MaxMessageRunes),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           kb,
	}
	var msg Message
	if err := c.call(ctx, "sendMessage", req, &msg); err != nil {
		return Message{}, err
	}
	return msg, nil
}

// SendDocument uploads a binary/text file directly to chatID via multipart/form-data (stdlib mime/multipart).
func (c *Client) SendDocument(ctx context.Context, chatID int64, filename string, data []byte, caption string) (Message, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	if err := mw.WriteField("chat_id", strconv.FormatInt(chatID, 10)); err != nil {
		return Message{}, err
	}
	if strings.TrimSpace(caption) != "" {
		if err := mw.WriteField("caption", TruncateTelegramHTML(caption, 1000)); err != nil {
			return Message{}, err
		}
		if err := mw.WriteField("parse_mode", "HTML"); err != nil {
			return Message{}, err
		}
	}
	part, err := mw.CreateFormFile("document", filename)
	if err != nil {
		return Message{}, err
	}
	if _, err := part.Write(data); err != nil {
		return Message{}, err
	}
	if err := mw.Close(); err != nil {
		return Message{}, err
	}

	contentType := mw.FormDataContentType()
	bodyBytes := buf.Bytes()
	var msg Message
	err = c.retryLoop(ctx, func() error {
		return c.doRaw(ctx, c.httpClient, "sendDocument", contentType, bodyBytes, &msg)
	})
	if err != nil {
		return Message{}, err
	}
	return msg, nil
}

// EditMessageText updates an existing message's HTML text and inline keyboard.
// Benign Telegram "message is not modified" responses are ignored and return nil.
func (c *Client) EditMessageText(ctx context.Context, chatID int64, messageID int, htmlText string, kb *InlineKeyboardMarkup) error {
	req := struct {
		ChatID                int64                 `json:"chat_id"`
		MessageID             int                   `json:"message_id"`
		Text                  string                `json:"text"`
		ParseMode             string                `json:"parse_mode"`
		DisableWebPagePreview bool                  `json:"disable_web_page_preview"`
		ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
	}{
		ChatID:                chatID,
		MessageID:             messageID,
		Text:                  TruncateTelegramHTML(htmlText, MaxMessageRunes),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           kb,
	}
	err := c.call(ctx, "editMessageText", req, nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.IsNotModified() {
		return nil
	}
	return err
}

// DeleteMessage deletes a message from a chat.
func (c *Client) DeleteMessage(ctx context.Context, chatID int64, messageID int) error {
	req := struct {
		ChatID    int64 `json:"chat_id"`
		MessageID int   `json:"message_id"`
	}{
		ChatID:    chatID,
		MessageID: messageID,
	}
	return c.call(ctx, "deleteMessage", req, nil)
}

// AnswerCallbackQuery acknowledges an inline button click to clear Telegram's loading spinner.
func (c *Client) AnswerCallbackQuery(ctx context.Context, callbackID, toastText string, showAlert bool) error {
	if strings.TrimSpace(callbackID) == "" {
		return nil
	}
	req := struct {
		CallbackQueryID string `json:"callback_query_id"`
		Text            string `json:"text,omitempty"`
		ShowAlert       bool   `json:"show_alert,omitzero"`
	}{
		CallbackQueryID: callbackID,
		Text:            truncateUTF16(toastText, 190),
		ShowAlert:       showAlert,
	}
	return c.call(ctx, "answerCallbackQuery", req, nil)
}

// SetMyCommands registers the slash-command menu shown in Telegram clients.
func (c *Client) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	req := struct {
		Commands []BotCommand `json:"commands"`
	}{
		Commands: commands,
	}
	return c.call(ctx, "setMyCommands", req, nil)
}

// ValidateCallbackData reports whether data satisfies Telegram's 1..64 byte constraint.
func ValidateCallbackData(data string) bool {
	return len(data) > 0 && len(data) <= MaxCallbackDataBytes
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

func truncateUTF16(s string, maxUnits int) string {
	if maxUnits <= 0 {
		return ""
	}
	if utf16Len(s) <= maxUnits {
		return s
	}
	if maxUnits == 1 {
		return "…"
	}
	budget := maxUnits - 1 // reserve 1 UTF-16 unit for '…'
	units := 0
	var out strings.Builder
	for _, r := range s {
		rl := max(1, utf16.RuneLen(r))
		if units+rl > budget {
			break
		}
		out.WriteRune(r)
		units += rl
	}
	out.WriteRune('…')
	return out.String()
}

func closingTagRunes(name string) int {
	return utf16Len(name) + 3
}

// TruncateTelegramHTML clips an HTML message to at most maxRunes UTF-16 code units without leaving
// half-written HTML tags, broken HTML entities, or unclosed formatting tags.
func TruncateTelegramHTML(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf16Len(s) <= maxRunes {
		return s
	}

	ellipsis := "\n…"
	if maxRunes < utf16Len(ellipsis) {
		ellipsis = "…"
	}
	ellipsisRunes := utf16Len(ellipsis)
	if maxRunes <= ellipsisRunes {
		return truncateUTF16(ellipsis, maxRunes)
	}

	var out strings.Builder
	var openTags []string
	runesWritten := 0
	closeStackRunes := 0

	for i := 0; i < len(s); {
		if s[i] == '<' {
			closeIdx := strings.IndexByte(s[i:], '>')
			if closeIdx < 0 {
				break
			}
			tag := s[i : i+closeIdx+1]
			tagRunes := utf16Len(tag)
			inner := strings.TrimSpace(tag[1 : len(tag)-1])

			if strings.HasPrefix(inner, "/") {
				name := strings.ToLower(strings.TrimSpace(inner[1:]))
				matchIdx := -1
				for j := len(openTags) - 1; j >= 0; j-- {
					if openTags[j] == name {
						matchIdx = j
						break
					}
				}
				nextCloseRunes := closeStackRunes
				if matchIdx >= 0 {
					nextCloseRunes -= closingTagRunes(openTags[matchIdx])
				}
				if runesWritten+tagRunes+nextCloseRunes+ellipsisRunes > maxRunes {
					break
				}
				out.WriteString(tag)
				runesWritten += tagRunes
				if matchIdx >= 0 {
					openTags = append(openTags[:matchIdx], openTags[matchIdx+1:]...)
					closeStackRunes = nextCloseRunes
				}
			} else if inner != "" && !strings.HasSuffix(inner, "/") {
				name := strings.ToLower(strings.Fields(inner)[0])
				addedClose := closingTagRunes(name)
				if runesWritten+tagRunes+closeStackRunes+addedClose+ellipsisRunes > maxRunes {
					break
				}
				out.WriteString(tag)
				runesWritten += tagRunes
				openTags = append(openTags, name)
				closeStackRunes += addedClose
			} else {
				if runesWritten+tagRunes+closeStackRunes+ellipsisRunes > maxRunes {
					break
				}
				out.WriteString(tag)
				runesWritten += tagRunes
			}
			i += closeIdx + 1
			continue
		}

		if s[i] == '&' {
			semiIdx := strings.IndexByte(s[i:], ';')
			if semiIdx > 0 && semiIdx <= 10 {
				ent := s[i : i+semiIdx+1]
				entRunes := utf16Len(ent)
				if runesWritten+entRunes+closeStackRunes+ellipsisRunes > maxRunes {
					break
				}
				out.WriteString(ent)
				runesWritten += entRunes
				i += semiIdx + 1
				continue
			}
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		rl := max(1, utf16.RuneLen(r))
		if runesWritten+rl+closeStackRunes+ellipsisRunes > maxRunes {
			break
		}
		out.WriteRune(r)
		runesWritten += rl
		i += size
	}

	for j := len(openTags) - 1; j >= 0; j-- {
		out.WriteString("</")
		out.WriteString(openTags[j])
		out.WriteByte('>')
	}
	out.WriteString(ellipsis)
	return out.String()
}
