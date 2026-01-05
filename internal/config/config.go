package config

import (
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	CheckInterval  time.Duration  `yaml:"check_interval"`
	DataDir        string         `yaml:"data_dir"`
	JEPBaseURL     string         `yaml:"jep_base_url"`
	MaxConcurrency int            `yaml:"max_concurrency"`
	Telegram       TelegramConfig `yaml:"telegram"`
	Claude         ClaudeConfig   `yaml:"claude"`
}

type TelegramConfig struct {
	BotToken string `yaml:"bot_token"`
	ChatID   int64  `yaml:"chat_id"`
}

type ClaudeConfig struct {
	APIKey    string `yaml:"api_key"`
	Model     string `yaml:"model"`
	MaxTokens int    `yaml:"max_tokens"`
}

func DefaultConfig() *Config {
	return &Config{
		CheckInterval:  time.Hour,
		DataDir:        "./data",
		JEPBaseURL:     "https://openjdk.org/jeps",
		MaxConcurrency: 5,
		Claude: ClaudeConfig{
			Model:     "claude-3-5-haiku-latest",
			MaxTokens: 500,
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, err
			}
		} else {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
	}

	cfg.applyEnvOverrides()

	return cfg, nil
}

func (c *Config) applyEnvOverrides() {
	if v := os.Getenv("CHECK_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.CheckInterval = d
		}
	}

	if v := os.Getenv("DATA_DIR"); v != "" {
		c.DataDir = v
	}

	if v := os.Getenv("JEP_BASE_URL"); v != "" {
		c.JEPBaseURL = v
	}

	if v := os.Getenv("MAX_CONCURRENCY"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.MaxConcurrency = n
		}
	}

	if v := os.Getenv("TELEGRAM_BOT_TOKEN"); v != "" {
		c.Telegram.BotToken = v
	}

	if v := os.Getenv("TELEGRAM_CHAT_ID"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			c.Telegram.ChatID = n
		}
	}

	if v := os.Getenv("CLAUDE_API_KEY"); v != "" {
		c.Claude.APIKey = v
	}

	if v := os.Getenv("CLAUDE_MODEL"); v != "" {
		c.Claude.Model = v
	}

	if v := os.Getenv("CLAUDE_MAX_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Claude.MaxTokens = n
		}
	}
}
