package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config — главная структура конфигурации приложения.
// Загружается один раз при старте из config.yaml.
type Config struct {
	Telegram TelegramConfig `yaml:"telegram"`
	OpenCode OpenCodeConfig `yaml:"opencode"`
	Service  ServiceConfig  `yaml:"service"`
}

type TelegramConfig struct {
	BotToken       string  `yaml:"bot_token"`
	AllowedChatIDs []int64 `yaml:"allowed_chat_ids"`
}

type OpenCodeConfig struct {
	Binary     string `yaml:"binary"`
	WorkingDir string `yaml:"working_dir"`
	Timeout    int    `yaml:"timeout"`
}

type ServiceConfig struct {
	FlushInterval    int `yaml:"flush_interval"`
	MaxMessageLength int `yaml:"max_message_length"`
}

// Load читает config.yaml и возвращает заполненную структуру.
// Если файл не найден — возвращает ошибку с понятным сообщением.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read config file %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("cannot parse config file: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// validate проверяет, что обязательные поля заполнены.
func (c *Config) validate() error {
	if c.Telegram.BotToken == "" {
		return fmt.Errorf("telegram.bot_token is required")
	}
	if len(c.Telegram.AllowedChatIDs) == 0 {
		return fmt.Errorf("telegram.allowed_chat_ids must contain at least one chat ID")
	}
	if c.OpenCode.Binary == "" {
		c.OpenCode.Binary = "opencode"
	}
	if c.OpenCode.Timeout == 0 {
		c.OpenCode.Timeout = 300
	}
	if c.Service.FlushInterval == 0 {
		c.Service.FlushInterval = 3
	}
	if c.Service.MaxMessageLength == 0 {
		c.Service.MaxMessageLength = 2000
	}
	return nil
}

// IsChatAllowed проверяет, что chat_id есть в белом списке.
// Это защита от несанкционированного доступа —
// даже если кто-то узнает username бота, он не сможет отправлять команды.
func (c *Config) IsChatAllowed(chatID int64) bool {
	for _, id := range c.Telegram.AllowedChatIDs {
		if id == chatID {
			return true
		}
	}
	return false
}
