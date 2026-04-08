package eino

import (
	"fmt"
	"strings"
	"time"
)

const SupportedProvider = "openai-compatible"

type ModelConfig struct {
	Provider     string
	Model        string
	APIKey       string
	BaseURL      string
	SystemPrompt string
	Timeout      time.Duration
	MaxToolSteps int
}

func (c ModelConfig) Validate() error {
	if strings.TrimSpace(c.Provider) != SupportedProvider {
		return fmt.Errorf("unsupported provider %q", c.Provider)
	}
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("model is required")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("api key is required")
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("base url is required")
	}

	return nil
}
