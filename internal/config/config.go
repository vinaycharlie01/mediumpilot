// Package config loads settings from a JSON file and the environment.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout = 15 * time.Second
	maxHTTPTimeout     = 2 * time.Minute
)

// Config holds validated settings. At most one of the four feed fields is set.
type Config struct {
	Username    string
	Publication string
	Topic       string
	FeedURL     string
	DraftsDir   string // absolute
	HTTPTimeout time.Duration
	LogLevel    slog.Level
}

type settings struct {
	Username    string `json:"username"`
	Publication string `json:"publication"`
	Topic       string `json:"topic"`
	FeedURL     string `json:"feed_url"`
	DraftsDir   string `json:"drafts_dir"`
	HTTPTimeout string `json:"http_timeout"`
	LogLevel    string `json:"log_level"`
}

// Load reads the file named by MEDIUMPILOT_CONFIG, or else
// ~/.mediumpilot/config.json if it exists, and then applies the environment.
func Load(getenv func(string) string, home string) (Config, error) {
	path := getenv("MEDIUMPILOT_CONFIG")
	optional := path == ""
	if optional {
		path = filepath.Join(home, ".mediumpilot", "config.json")
	}
	raw, err := readFile(expandHome(path, home), optional)
	if err != nil {
		return Config{}, err
	}
	raw.applyEnvironment(getenv)
	return raw.validate(home)
}

func readFile(path string, optional bool) (settings, error) {
	var raw settings
	data, err := os.ReadFile(path)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return raw, nil
	}
	if err != nil {
		return raw, fmt.Errorf("read config: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields() // a misspelled key must not be ignored silently
	if err := decoder.Decode(&raw); err != nil {
		return raw, fmt.Errorf("parse config: %w", err)
	}
	return raw, nil
}

func (s *settings) applyEnvironment(getenv func(string) string) {
	feed := settings{
		Username:    getenv("MEDIUMPILOT_USERNAME"),
		Publication: getenv("MEDIUMPILOT_PUBLICATION"),
		Topic:       getenv("MEDIUMPILOT_TOPIC"),
		FeedURL:     getenv("MEDIUMPILOT_FEED_URL"),
	}
	// The four are one choice, so a feed from the environment replaces the
	// file's feed even when the two are of different kinds.
	if feed.feedCount() > 0 {
		s.Username, s.Publication, s.Topic, s.FeedURL = feed.Username, feed.Publication, feed.Topic, feed.FeedURL
	}
	for name, field := range map[string]*string{
		"MEDIUMPILOT_DRAFTS_DIR":   &s.DraftsDir,
		"MEDIUMPILOT_HTTP_TIMEOUT": &s.HTTPTimeout,
		"MEDIUMPILOT_LOG_LEVEL":    &s.LogLevel,
	} {
		if value := getenv(name); value != "" {
			*field = value
		}
	}
}

func (s *settings) feedCount() int {
	count := 0
	for _, value := range []string{s.Username, s.Publication, s.Topic, s.FeedURL} {
		if value != "" {
			count++
		}
	}
	return count
}

func (s *settings) validate(home string) (Config, error) {
	if s.feedCount() > 1 {
		return Config{}, errors.New("config: set only one of username, publication, topic and feed_url")
	}
	cfg := Config{
		Username:    strings.TrimPrefix(s.Username, "@"),
		Publication: s.Publication,
		Topic:       s.Topic,
		FeedURL:     s.FeedURL,
		DraftsDir:   filepath.Join(home, ".mediumpilot", "drafts"),
		HTTPTimeout: defaultHTTPTimeout,
	}
	if s.DraftsDir != "" {
		cfg.DraftsDir = filepath.Clean(expandHome(s.DraftsDir, home))
	}
	if !filepath.IsAbs(cfg.DraftsDir) {
		return Config{}, errors.New("config: drafts_dir must be an absolute path or start with ~/")
	}
	if s.HTTPTimeout != "" {
		timeout, err := time.ParseDuration(s.HTTPTimeout)
		if err != nil || timeout <= 0 || timeout > maxHTTPTimeout {
			return Config{}, fmt.Errorf("config: http_timeout must be a duration such as 15s, at most %s", maxHTTPTimeout)
		}
		cfg.HTTPTimeout = timeout
	}
	if s.LogLevel != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(s.LogLevel)); err != nil {
			return Config{}, errors.New("config: log_level must be debug, info, warn or error")
		}
	}
	return cfg, nil
}

// expandHome exists because Claude Desktop starts the server without a shell.
func expandHome(path, home string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
