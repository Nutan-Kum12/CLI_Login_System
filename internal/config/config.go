package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL      string
	SessionTimeout   time.Duration
	LockoutThreshold int
	LockoutDuration  time.Duration
	TOTPIssuer       string
}

func Load() Config {
	loadEnvFile(".env")
	return Config{
		DatabaseURL:      getEnv("DATABASE_URL", "cli_user:cli_password@tcp(127.0.0.1:3306)/cli_login_system?parseTime=true"),
		SessionTimeout:   getEnvDurationMinutes("SESSION_TIMEOUT_MINUTES", 30),
		LockoutThreshold: getEnvInt("LOCKOUT_THRESHOLD", 5),
		LockoutDuration:  getEnvDurationMinutes("LOCKOUT_DURATION_MINUTES", 15),
		TOTPIssuer:       getEnv("TOTP_ISSUER", "CLI Login System"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvDurationMinutes(key string, fallback int) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return time.Duration(fallback) * time.Minute
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return time.Duration(fallback) * time.Minute
	}
	return time.Duration(parsed) * time.Minute
}

func loadEnvFile(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"`)
		if key != "" {
			_ = os.Setenv(key, value)
		}
	}
}
