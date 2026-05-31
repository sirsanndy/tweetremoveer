package config

import "os"

type Config struct {
	DatabaseDSN     string
	ValkeyAddr      string
	VaultAddr       string
	VaultToken      string
	VaultSecretPath string
	LogLevel        string
	LogDir          string
	LogPrefix       string
}

func Load() *Config {
	return &Config{
		DatabaseDSN:     getEnv("DB_DSN", ""),
		ValkeyAddr:      getEnv("VALKEY_ADDR", "localhost:6379"),
		VaultAddr:       getEnv("VAULT_ADDR", "http://127.0.0.1:8200"),
		VaultToken:      getEnv("VAULT_TOKEN", ""),
		VaultSecretPath: getEnv("VAULT_SECRET_PATH", "secret/twitter"),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		LogDir:          getEnv("LOG_DIR", "logs"),
		LogPrefix:       getEnv("LOG_PREFIX", "tweetcli"),
	}
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
