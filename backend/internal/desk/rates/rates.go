// Package rates prices the tokens a session used.
//
// The tables are the vendors' public list prices, in US dollars per million
// tokens. A model that is in none has no price: the deck then shows the cost
// as "at least". It never borrows the price of a model with a similar name.
package rates

import (
	"regexp"
	"strings"
)

// Tokens is what one model used.
type Tokens struct {
	Input     int64 // not cached
	Output    int64
	CacheRead int64
	Write5m   int64 // written to the cache for five minutes
	Write1h   int64 // written to the cache for an hour
}

// Plus is the sum of a and b.
func (a Tokens) Plus(b Tokens) Tokens {
	return Tokens{a.Input + b.Input, a.Output + b.Output, a.CacheRead + b.CacheRead, a.Write5m + b.Write5m, a.Write1h + b.Write1h}
}

// Minus is a without b.
func (a Tokens) Minus(b Tokens) Tokens {
	return Tokens{a.Input - b.Input, a.Output - b.Output, a.CacheRead - b.CacheRead, a.Write5m - b.Write5m, a.Write1h - b.Write1h}
}

// Prompt is everything a request read: cached, written to the cache or not.
func (a Tokens) Prompt() int64 { return a.Input + a.CacheRead + a.Write5m + a.Write1h }

// Tariff says which of a model's prices a request pays.
type Tariff struct {
	Model string
	Long  bool // the prompt was over LongPrompt
	Fast  bool // fast mode
}

// LongPrompt is the prompt size over which some models cost more.
const LongPrompt = 100_000

// Price is a model's price, in dollars per million tokens. An hour's cache
// write costs CacheWrite too when Write1h is zero.
type Price struct {
	Input, Output, CacheRead, CacheWrite, Write1h float64
}

func (p Price) of(t Tokens) float64 {
	hour := p.Write1h
	if hour == 0 {
		hour = p.CacheWrite
	}
	return (float64(t.Input)*p.Input + float64(t.Output)*p.Output + float64(t.CacheRead)*p.CacheRead +
		float64(t.Write5m)*p.CacheWrite + float64(t.Write1h)*hour) / 1e6
}

func (p Price) times(k float64) Price {
	return Price{p.Input * k, p.Output * k, p.CacheRead * k, p.CacheWrite * k, p.Write1h * k}
}

// Cost is the price of t, and whether the tariff's price is known (0 when it
// isn't). own holds prices from the configuration, by model id: they win.
func Cost(of Tariff, t Tokens, own map[string]Price) (usd float64, known bool) {
	p, known := priceOf(of, own)
	return p.of(t), known
}

func priceOf(of Tariff, own map[string]Price) (Price, bool) {
	if p, ok := own[of.Model]; ok {
		return p, true
	}
	id := strings.ToLower(strings.TrimSpace(of.Model))
	if name, ok := strings.CutPrefix(id, "claude-"); ok {
		name = claudeSuffix.ReplaceAllString(name, "")
		p, ok := claude[name]
		if of.Long {
			if long, dearer := claudeLong[name]; dearer {
				p = long
			}
		}
		if of.Fast {
			if !claudeFast[name] {
				return Price{}, false
			}
			p = p.times(2)
		}
		return p, ok
	}
	p, ok := openAI[openAIDate.ReplaceAllString(strings.TrimPrefix(id, "openai/"), "")]
	return p, ok
}

// claudeSuffix: a release date, or the mark of the long context window.
var claudeSuffix = regexp.MustCompile(`(?:-\d{8})?(?:\[1m\])?$`)

// openAIDate: a release date.
var openAIDate = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)

// Claude models, by id without "claude-". Read on 22 December 2026 from
// https://platform.claude.com/docs/en/about-claude/pricing (cache writes:
// five minutes, one hour).
var claude = map[string]Price{
	"fable-5-2":  {Input: 8, Output: 40, CacheRead: 0.20, CacheWrite: 10, Write1h: 16},
	"mythos-5-2": {Input: 8, Output: 40, CacheRead: 0.20, CacheWrite: 10, Write1h: 16},
	"fable-5-1":  {Input: 10, Output: 50, CacheRead: 0.25, CacheWrite: 12.5, Write1h: 20},
	"mythos-5-1": {Input: 10, Output: 50, CacheRead: 0.25, CacheWrite: 12.5, Write1h: 20},
	"fable-5":    {Input: 10, Output: 50, CacheRead: 1, CacheWrite: 12.5, Write1h: 20},
	"mythos-5":   {Input: 10, Output: 50, CacheRead: 1, CacheWrite: 12.5, Write1h: 20},
	"opus-5-6":   {Input: 4, Output: 20, CacheRead: 0.20, CacheWrite: 5, Write1h: 8},
	"opus-5-5":   {Input: 4, Output: 20, CacheRead: 0.20, CacheWrite: 5, Write1h: 8},
	"opus-5":     {Input: 5, Output: 25, CacheRead: 0.50, CacheWrite: 6.25, Write1h: 10},
	"opus-4-8":   {Input: 5, Output: 25, CacheRead: 0.50, CacheWrite: 6.25, Write1h: 10},
	"opus-4-7":   {Input: 5, Output: 25, CacheRead: 0.50, CacheWrite: 6.25, Write1h: 10},
	"opus-4-6":   {Input: 5, Output: 25, CacheRead: 0.50, CacheWrite: 6.25, Write1h: 10},
	"opus-4-5":   {Input: 5, Output: 25, CacheRead: 0.50, CacheWrite: 6.25, Write1h: 10},
	"opus-4-1":   {Input: 15, Output: 75, CacheRead: 1.50, CacheWrite: 18.75, Write1h: 30},
	"opus-4":     {Input: 15, Output: 75, CacheRead: 1.50, CacheWrite: 18.75, Write1h: 30},
	"sonnet-5-6": {Input: 2, Output: 10, CacheRead: 0.10, CacheWrite: 2.5, Write1h: 4},
	"sonnet-5-5": {Input: 2, Output: 10, CacheRead: 0.10, CacheWrite: 2.5, Write1h: 4},
	"sonnet-5":   {Input: 2, Output: 10, CacheRead: 0.20, CacheWrite: 2.5, Write1h: 4},
	"sonnet-4-6": {Input: 3, Output: 15, CacheRead: 0.30, CacheWrite: 3.75, Write1h: 6},
	"sonnet-4-5": {Input: 3, Output: 15, CacheRead: 0.30, CacheWrite: 3.75, Write1h: 6},
	"sonnet-4":   {Input: 3, Output: 15, CacheRead: 0.30, CacheWrite: 3.75, Write1h: 6},
	"haiku-5-5":  {Input: 0.10, Output: 0.50, CacheRead: 0.01, CacheWrite: 0.125, Write1h: 0.20},
	"haiku-4-5":  {Input: 1, Output: 5, CacheRead: 0.10, CacheWrite: 1.25, Write1h: 2},
}

// claudeLong: the models that cost more when the prompt is over LongPrompt.
var claudeLong = map[string]Price{
	"haiku-5-5": {Input: 0.50, Output: 2.50, CacheRead: 0.05, CacheWrite: 0.625, Write1h: 1},
}

// claudeFast: the models with a fast mode; it costs twice as much on each.
var claudeFast = map[string]bool{"fable-5-2": true, "mythos-5-2": true, "opus-5-6": true, "opus-5-5": true, "opus-5": true}

// The OpenAI models Codex runs. Nidō's own table, not checked again on 22
// December 2026. OpenAI doesn't charge for writing to the cache.
var openAI = map[string]Price{
	"gpt-5":              {Input: 1.25, Output: 10, CacheRead: 0.125},
	"gpt-5-codex":        {Input: 1.25, Output: 10, CacheRead: 0.125},
	"gpt-5-mini":         {Input: 0.25, Output: 2, CacheRead: 0.025},
	"gpt-5-nano":         {Input: 0.05, Output: 0.40, CacheRead: 0.005},
	"gpt-5.1":            {Input: 1.25, Output: 10, CacheRead: 0.125},
	"gpt-5.1-codex":      {Input: 1.25, Output: 10, CacheRead: 0.125},
	"gpt-5.1-codex-max":  {Input: 1.25, Output: 10, CacheRead: 0.125},
	"gpt-5.1-codex-mini": {Input: 0.25, Output: 2, CacheRead: 0.025},
	"codex-mini-latest":  {Input: 1.50, Output: 6, CacheRead: 0.375},
	"o3":                 {Input: 2, Output: 8, CacheRead: 0.50},
	"o4-mini":            {Input: 1.10, Output: 4.40, CacheRead: 0.275},
	"gpt-4.1":            {Input: 2, Output: 8, CacheRead: 0.50},
}
