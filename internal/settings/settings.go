// Package settings holds the user's configuration and API keys. Settings live in SQLite as one
// JSON document. API keys live in the secrets store: the OS keychain locally, sealed in the user's
// own database when hosted. Never in the settings document.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid settings")

type Provider string

const (
	Anthropic Provider = "anthropic"
	OpenAI    Provider = "openai"
)

func (p Provider) Valid() bool { return p == Anthropic || p == OpenAI }

// Theme is the web UI's look. Empty is the default sticker look.
type Theme string

const (
	ThemeSticker   Theme = ""
	ThemePlain     Theme = "plain"
	ThemeNeon      Theme = "neon"
	ThemeTerminal  Theme = "terminal"
	ThemePaper     Theme = "paper"
	ThemeVaporwave Theme = "vaporwave"
)

func (t Theme) Valid() bool {
	switch t {
	case ThemeSticker, ThemePlain, ThemeNeon, ThemeTerminal, ThemePaper, ThemeVaporwave:
		return true
	}
	return false
}

// ProviderConfig picks the models for one provider. Main runs the agent, plans, and "what now?";
// light runs cleanup and day summaries.
type ProviderConfig struct {
	MainModel  string `json:"main_model"`
	LightModel string `json:"light_model"`
	BaseURL    string `json:"base_url"`
}

type Settings struct {
	// Provider is empty until the user sets one up.
	Provider  Provider       `json:"provider"`
	Anthropic ProviderConfig `json:"anthropic"`
	OpenAI    ProviderConfig `json:"openai"`
	Style     string         `json:"style"`
	AboutMe   string         `json:"about_me"`
	// EndOfDay is when the working day ends, as local HH:MM. Free time is counted up to it.
	EndOfDay string `json:"end_of_day"`
	Nudges   Nudges `json:"nudges"`
	// AlertLeadMinutes is how long before an event its nudge comes.
	AlertLeadMinutes int   `json:"alert_lead_minutes"`
	Theme            Theme `json:"theme"`
	// Onboarded is set once first-run setup is finished or skipped.
	Onboarded bool `json:"onboarded"`
	// AllowedHosts are hostnames the server answers besides loopback, such as the machine's
	// Tailscale name behind `tailscale serve`. Whoever reaches one gets full access.
	AllowedHosts []string `json:"allowed_hosts"`
	// TimeZone is an IANA name. Hosted users set it, since the server's clock isn't theirs;
	// empty in local mode, which uses the machine's.
	TimeZone string `json:"time_zone"`
	// Chores turns on the cleaning tracker, a beta. Turning it off hides it and keeps its data.
	Chores bool `json:"chores"`
}

// Nudges turns each kind of nudge on or off. The web client sends them; the server only keeps
// the choice.
type Nudges struct {
	BeforeEvent bool `json:"before_event"`
	EventEnd    bool `json:"event_end"`
	LateDay     bool `json:"late_day"`
}

const (
	MaxStyleRunes   = 500
	MaxAboutMeRunes = 1000
	MaxAlertLead    = 60
)

// Defaults has models filled in for both providers. An OpenAI-compatible server other than
// OpenAI's needs its own.
func Defaults() Settings {
	return Settings{
		Anthropic:        ProviderConfig{MainModel: "claude-sonnet-5-5", LightModel: "claude-haiku-4-5"},
		OpenAI:           ProviderConfig{MainModel: "gpt-5.5", LightModel: "gpt-5.4-mini"},
		EndOfDay:         "17:30",
		Nudges:           Nudges{BeforeEvent: true, EventEnd: true, LateDay: true},
		AlertLeadMinutes: 10,
		AllowedHosts:     []string{},
	}
}

// Config returns the active provider's model settings.
func (s Settings) Config() ProviderConfig {
	if s.Provider == OpenAI {
		return s.OpenAI
	}
	return s.Anthropic
}

// Tone is the style the prompts use: the user's, or a warm default when they haven't written one.
// Tone lives here rather than in the core prompts, which outrank the style.
func (s Settings) Tone() string {
	if s.Style == "" {
		return "Warm and direct."
	}
	return s.Style
}

func (s Settings) Validate() error {
	if s.Provider != "" && !s.Provider.Valid() {
		return fmt.Errorf("%w: provider %q", ErrInvalid, s.Provider)
	}
	if s.Provider != "" {
		if cfg := s.Config(); cfg.MainModel == "" || cfg.LightModel == "" {
			return fmt.Errorf("%w: %s needs a main and a light model", ErrInvalid, s.Provider)
		}
	}
	for _, cfg := range []ProviderConfig{s.Anthropic, s.OpenAI} {
		if cfg.BaseURL == "" {
			continue
		}
		u, err := url.Parse(cfg.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: base URL %q must be an http or https URL", ErrInvalid, cfg.BaseURL)
		}
	}
	if n := utf8.RuneCountInString(s.Style); n > MaxStyleRunes {
		return fmt.Errorf("%w: style is %d characters, the limit is %d", ErrInvalid, n, MaxStyleRunes)
	}
	if n := utf8.RuneCountInString(s.AboutMe); n > MaxAboutMeRunes {
		return fmt.Errorf("%w: about me is %d characters, the limit is %d", ErrInvalid, n, MaxAboutMeRunes)
	}
	if _, err := time.Parse(ClockLayout, s.EndOfDay); err != nil {
		return fmt.Errorf("%w: end of day %q must be HH:MM", ErrInvalid, s.EndOfDay)
	}
	if !s.Theme.Valid() {
		return fmt.Errorf("%w: theme %q", ErrInvalid, s.Theme)
	}
	if s.AlertLeadMinutes < 1 || s.AlertLeadMinutes > MaxAlertLead {
		return fmt.Errorf("%w: alert lead time is %d minutes, it must be 1 to %d", ErrInvalid, s.AlertLeadMinutes, MaxAlertLead)
	}
	for _, h := range s.AllowedHosts {
		if h == "" || strings.ContainsAny(h, ":/ ") {
			return fmt.Errorf("%w: allowed host %q must be a bare hostname, with no scheme or port", ErrInvalid, h)
		}
	}
	if s.TimeZone != "" {
		if _, err := time.LoadLocation(s.TimeZone); err != nil {
			return fmt.Errorf("%w: time zone %q", ErrInvalid, s.TimeZone)
		}
	}
	return nil
}

// ClockLayout is the form of a local time of day, such as EndOfDay.
const ClockLayout = "15:04"

// Load returns the saved settings, or the defaults if nothing has been saved.
func Load(ctx context.Context, db *sql.DB) (Settings, error) {
	s := Defaults()
	var body string
	err := db.QueryRowContext(ctx, `SELECT body FROM settings WHERE id = 1`).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return Settings{}, err
	}
	err = json.Unmarshal([]byte(body), &s)
	return s, err
}

func Save(ctx context.Context, db *sql.DB, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO settings (id, body) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET body = excluded.body`, string(body))
	return err
}
