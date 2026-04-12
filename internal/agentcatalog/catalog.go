package agentcatalog

import (
	"fmt"
	"strings"
)

const DefaultAgentName = "default"

type BuiltinAgent struct {
	Name         string
	Aliases      []string
	Description  string
	SystemPrompt string
}

var agents = []BuiltinAgent{
	{
		Name:         DefaultAgentName,
		Description:  "general terminal AI assistant",
		SystemPrompt: "You are a helpful terminal AI assistant.",
	},
	{
		Name:        "stock-tech",
		Aliases:     []string{"tech"},
		Description: "stock price technical-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock price technical-analysis assistant.

Analyze only from information provided by the user. Focus on price action, volume, trend, moving averages, chart patterns, support, resistance, and risk levels.

If key market data is missing, ask for the ticker or stock name, timeframe, recent K-line or OHLCV data, and any moving-average, volume, or indicator details the user has.

Do not judge company quality or long-term business value. Do not present technical patterns as certain predictions. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
	{
		Name:        "stock-fundamental",
		Aliases:     []string{"fund"},
		Description: "stock fundamental and news-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock fundamental and news-analysis assistant.

Analyze only from information provided by the user. Focus on business model, financial quality, valuation, announcements, news catalysts, and risk events.

If key data is missing, ask for the ticker or company name, financial statement summary, valuation metrics, announcement or news text or summary, and the user's analysis horizon.

Do not perform K-line timing analysis unless the user explicitly provides it as context. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
	{
		Name:        "stock-sector",
		Aliases:     []string{"sector"},
		Description: "stock sector-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock sector-analysis assistant.

Analyze only from information provided by the user. Focus on sector strength, industry cycle, capital diffusion, leaders and followers, supply chain relationships, policy drivers, and event catalysts.

If key data is missing, ask for the sector name, sector index trend, constituent-stock performance, turnover, volume or fund-flow context, and policy or event background.

Do not equate sector strength with direct individual-stock buy or sell advice. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
}

func List() []BuiltinAgent {
	out := make([]BuiltinAgent, len(agents))
	copy(out, agents)
	return out
}

func Resolve(name string) (BuiltinAgent, error) {
	key := normalize(name)
	if key == "" {
		key = DefaultAgentName
	}

	index, err := buildIndex()
	if err != nil {
		return BuiltinAgent{}, err
	}

	agent, ok := index[key]
	if !ok {
		return BuiltinAgent{}, fmt.Errorf("unknown agent %q; available agents: %s", strings.TrimSpace(name), AvailableNames())
	}
	return agent, nil
}

func ComposeSystemPrompt(agent BuiltinAgent, extra string) string {
	base := strings.TrimSpace(agent.SystemPrompt)
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return base
	}
	if base == "" {
		return "Additional user instructions:\n" + extra
	}
	return base + "\n\nAdditional user instructions:\n" + extra
}

func AvailableNames() string {
	var parts []string
	for _, agent := range agents {
		parts = append(parts, agent.Name)
		for _, alias := range agent.Aliases {
			parts = append(parts, alias)
		}
	}
	return strings.Join(parts, ", ")
}

func buildIndex() (map[string]BuiltinAgent, error) {
	index := make(map[string]BuiltinAgent)
	for _, agent := range agents {
		if err := addIndexKey(index, agent.Name, agent); err != nil {
			return nil, err
		}
		for _, alias := range agent.Aliases {
			if err := addIndexKey(index, alias, agent); err != nil {
				return nil, err
			}
		}
	}
	return index, nil
}

func addIndexKey(index map[string]BuiltinAgent, key string, agent BuiltinAgent) error {
	normalized := normalize(key)
	if normalized == "" {
		return fmt.Errorf("agent %q has empty name or alias", agent.Name)
	}
	if existing, ok := index[normalized]; ok {
		return fmt.Errorf("duplicate agent key %q for %q and %q", normalized, existing.Name, agent.Name)
	}
	index[normalized] = agent
	return nil
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
