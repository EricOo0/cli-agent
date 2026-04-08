package app

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	DefaultProvider     = "openai-compatible"
	DefaultSystemPrompt = "You are a helpful terminal AI assistant."
	DefaultTimeout      = 2 * time.Minute
)

type Config struct {
	Provider     string
	Model        string
	APIKey       string
	BaseURL      string
	SystemPrompt string
	Timeout      time.Duration
	DBPath       string
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		Provider:     firstNonEmpty(os.Getenv("AGENT_PROVIDER"), DefaultProvider),
		Model:        strings.TrimSpace(os.Getenv("AGENT_MODEL")),
		APIKey:       strings.TrimSpace(os.Getenv("AGENT_API_KEY")),
		BaseURL:      strings.TrimSpace(os.Getenv("AGENT_BASE_URL")),
		SystemPrompt: firstNonEmpty(os.Getenv("AGENT_SYSTEM_PROMPT"), DefaultSystemPrompt),
		Timeout:      DefaultTimeout,
		DBPath:       firstNonEmpty(os.Getenv("AGENT_DB_PATH"), ".cli-agent/agent.db"),
	}

	if rawTimeout := strings.TrimSpace(os.Getenv("AGENT_TIMEOUT")); rawTimeout != "" {
		timeout, err := time.ParseDuration(rawTimeout)
		if err != nil {
			return Config{}, fmt.Errorf("parse AGENT_TIMEOUT: %w", err)
		}
		cfg.Timeout = timeout
	}

	return cfg, nil
}

func (c Config) ValidateForChat() error {
	var missing []string

	if strings.TrimSpace(c.Model) == "" {
		missing = append(missing, "AGENT_MODEL")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		missing = append(missing, "AGENT_API_KEY")
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		missing = append(missing, "AGENT_BASE_URL")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required chat config: %s", strings.Join(missing, ", "))
	}

	if strings.TrimSpace(c.Provider) != DefaultProvider {
		return fmt.Errorf("unsupported AGENT_PROVIDER %q, only %q is supported in phase 2", c.Provider, DefaultProvider)
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return fmt.Errorf("AGENT_DB_PATH cannot be empty")
	}

	return nil
}

func firstNonEmpty(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}

	return value
}
