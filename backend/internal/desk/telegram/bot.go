package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

// The part of the Bot API this package uses: https://core.telegram.org/bots/api

const botAPI = "https://api.telegram.org"

// pollFor is how long Telegram holds a getUpdates with nothing to say.
const pollFor = 50 * time.Second

// Bot talks to Telegram as one bot.
type Bot struct {
	base, token string
	client      *http.Client
	skew        atomic.Int64 // Telegram's clock minus this computer's, in nanoseconds
}

// NewBot uses the token @BotFather gave.
func NewBot(token string) *Bot { return NewBotAt(botAPI, token) }

// NewBotAt is NewBot with another server in Telegram's place (tests).
func NewBotAt(base, token string) *Bot {
	return &Bot{base: base, token: token, client: &http.Client{
		// The token is in the address: it goes nowhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// User is a person or a bot.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// Message is one message in a chat.
type Message struct {
	ID   int64 `json:"message_id"`
	From *User `json:"from"`
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Date    int64    `json:"date"`
	Text    string   `json:"text"`
	ReplyTo *Message `json:"reply_to_message"`
}

// Update is something that happened: a message, or a button pressed.
type Update struct {
	ID       int64    `json:"update_id"`
	Message  *Message `json:"message"`
	Callback *struct {
		ID      string   `json:"id"`
		From    User     `json:"from"`
		Message *Message `json:"message"`
		Data    string   `json:"data"`
	} `json:"callback_query"`
}

type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

// markup goes under a message: rows of buttons, or a reply field opened.
type markup struct {
	Rows       [][]button `json:"inline_keyboard,omitempty"`
	ForceReply bool       `json:"force_reply,omitempty"`
}

// Failure is Telegram's refusal.
type Failure struct {
	Code  int
	Why   string
	After time.Duration // how long it asks to wait
}

func (f *Failure) Error() string { return fmt.Sprintf("Telegram: %d %s", f.Code, f.Why) }

func refused(err error, code int) bool {
	var f *Failure
	return errors.As(err, &f) && f.Code == code
}

// call runs method with args and reads its result into result (may be nil).
// No error it returns holds the token.
func (b *Bot) call(ctx context.Context, method string, args, result any) error {
	limit := 20 * time.Second
	if method == "getUpdates" {
		limit += pollFor
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	body, err := json.Marshal(args)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+"/bot"+b.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return errors.New("the bot's token is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		var where *url.Error // it quotes the address
		if errors.As(err, &where) {
			err = where.Err
		}
		return fmt.Errorf("Telegram not reached: %w", err)
	}
	defer resp.Body.Close()
	if at, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
		b.skew.Store(int64(time.Until(at)))
	}
	var answer struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Code        int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&answer); err != nil {
		return &Failure{Code: resp.StatusCode, Why: "unexpected answer"}
	}
	if !answer.OK {
		return &Failure{Code: answer.Code, Why: answer.Description, After: time.Duration(answer.Parameters.RetryAfter) * time.Second}
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(answer.Result, result)
}

// now is the time on Telegram's clock.
func (b *Bot) now() time.Time { return time.Now().Add(time.Duration(b.skew.Load())) }

// Me is the bot itself.
func (b *Bot) Me(ctx context.Context) (User, error) {
	var u User
	return u, b.call(ctx, "getMe", struct{}{}, &u)
}

// Updates waits up to wait for updates numbered from on. Telegram forgets
// those before from.
func (b *Bot) Updates(ctx context.Context, from int64, wait time.Duration) ([]Update, error) {
	var list []Update
	err := b.call(ctx, "getUpdates", map[string]any{"offset": from, "timeout": int(wait.Seconds()),
		"allowed_updates": []string{"message", "callback_query"}}, &list)
	return list, err
}

// Commands sets what the chat's menu lists.
func (b *Bot) Commands(ctx context.Context) error {
	type command struct {
		Name string `json:"command"`
		Text string `json:"description"`
	}
	return b.call(ctx, "setMyCommands", map[string]any{"commands": []command{
		{lang.Pick("sessioni", "sessions"), lang.Pick("Le sessioni aperte sul computer", "The sessions open on the computer")},
		{lang.Pick("pausa", "pause"), lang.Pick("Ferma gli avvisi", "Stop the notices")},
		{lang.Pick("riprendi", "resume"), lang.Pick("Riaccende gli avvisi", "Turn the notices back on")},
		{lang.Pick("aiuto", "help"), lang.Pick("Che cosa posso fare", "What I can do")},
	}}, nil)
}

// Send writes text in chat, as it is: no part of it is read as formatting.
func (b *Bot) Send(ctx context.Context, chat int64, text string, under *markup) (int64, error) {
	args := map[string]any{"chat_id": chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true}}
	if under != nil {
		args["reply_markup"] = under
	}
	var m Message
	err := b.insist(ctx, "sendMessage", args, &m)
	return m.ID, err
}

// Edit replaces a message's text and takes its buttons away.
func (b *Bot) Edit(ctx context.Context, chat, id int64, text string) error {
	return b.insist(ctx, "editMessageText", map[string]any{"chat_id": chat, "message_id": id, "text": text,
		"link_preview_options": map[string]bool{"is_disabled": true}}, nil)
}

// Told ends a button's wait with a short note.
func (b *Bot) Told(ctx context.Context, callback, note string) error {
	return b.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": callback, "text": cut(note, 200)}, nil)
}

// insist tries again what a moment's trouble stopped, until ctx ends.
func (b *Bot) insist(ctx context.Context, method string, args, result any) error {
	pause := time.Second
	for {
		err := b.call(ctx, method, args, result)
		if err == nil {
			return nil
		}
		var f *Failure
		if errors.As(err, &f) {
			if f.Code != http.StatusTooManyRequests && f.Code < 500 {
				return err
			}
			pause = max(pause, f.After)
		}
		if !sleep(ctx, pause) {
			return err
		}
		pause = min(2*pause, 30*time.Second)
	}
}

// sleep waits for d; false when ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
