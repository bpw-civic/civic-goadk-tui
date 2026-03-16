package config

import (
	"errors"
	"os"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	CivicURL   string // CIVIC_URL — Civic MCP endpoint
	CivicToken string // CIVIC_TOKEN — Civic bearer token

	OpenRouterAPIKey string // OPENROUTER_API_KEY
	OpenRouterModel  string // OPENROUTER_MODEL — e.g. "anthropic/claude-sonnet-4"
}

// Load reads configuration from environment variables and validates that all
// required values are present.
func Load() (*Config, error) {
	c := &Config{
		CivicURL:         os.Getenv("CIVIC_URL"),
		CivicToken:       os.Getenv("CIVIC_TOKEN"),
		OpenRouterAPIKey: os.Getenv("OPENROUTER_API_KEY"),
		OpenRouterModel:  os.Getenv("OPENROUTER_MODEL"),
	}

	var missing []string
	if c.CivicURL == "" {
		missing = append(missing, "CIVIC_URL")
	}
	if c.CivicToken == "" {
		missing = append(missing, "CIVIC_TOKEN")
	}
	if c.OpenRouterAPIKey == "" {
		missing = append(missing, "OPENROUTER_API_KEY")
	}
	if c.OpenRouterModel == "" {
		c.OpenRouterModel = "anthropic/claude-sonnet-4"
	}

	if len(missing) > 0 {
		return nil, errors.New("missing required environment variables: " + joinComma(missing))
	}

	return c, nil
}

func joinComma(ss []string) string {
	switch len(ss) {
	case 0:
		return ""
	case 1:
		return ss[0]
	default:
		out := ss[0]
		for _, s := range ss[1:] {
			out += ", " + s
		}
		return out
	}
}
