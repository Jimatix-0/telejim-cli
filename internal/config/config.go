package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// Config holds application settings. Secrets can come from config.yaml or env.
type Config struct {
	Telegram struct {
		APIID   int    `yaml:"api_id"`
		APIHash string `yaml:"api_hash"`
		Phone   string `yaml:"phone"`
	} `yaml:"telegram"`
	SessionDir string `yaml:"session_dir"`
	Mock       bool   `yaml:"mock"`
}

// Load reads config.yaml (if present), then .env, then applies TELEJIM_* overrides.
func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		SessionDir: ".telejim",
	}

	if data, err := os.ReadFile("config.yaml"); err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config.yaml: %w", err)
		}
	}

	applyEnv(cfg)

	if cfg.SessionDir == "" {
		cfg.SessionDir = ".telejim"
	}
	cfg.SessionDir = filepath.Clean(cfg.SessionDir)

	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("TELEJIM_API_ID"); v != "" {
		if id, err := strconv.Atoi(v); err == nil {
			cfg.Telegram.APIID = id
		}
	}
	if v := os.Getenv("TELEJIM_API_HASH"); v != "" {
		cfg.Telegram.APIHash = v
	}
	if v := os.Getenv("TELEJIM_PHONE"); v != "" {
		cfg.Telegram.Phone = v
	}
	if v := os.Getenv("TELEJIM_SESSION_DIR"); v != "" {
		cfg.SessionDir = v
	}
	if v := os.Getenv("TELEJIM_MOCK"); v != "" {
		cfg.Mock = v == "1" || v == "true" || v == "yes"
	}
}

// HasCredentials reports whether Telegram API credentials are configured.
func (c *Config) HasCredentials() bool {
	return c.Telegram.APIID > 0 && c.Telegram.APIHash != ""
}

// Validate returns an error if live mode is requested without credentials.
func (c *Config) Validate() error {
	if c.Mock {
		return nil
	}
	if !c.HasCredentials() {
		return fmt.Errorf("telegram api_id and api_hash required (config.yaml or TELEJIM_* env); set mock: true or TELEJIM_MOCK=true to run offline")
	}
	return nil
}
