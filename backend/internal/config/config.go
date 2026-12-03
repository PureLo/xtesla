package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	ListenAddr    string
	DatabaseHost  string
	DatabasePort  string
	DatabaseName  string
	DatabaseUser  string
	DatabasePass  string
	WebPassword   string
	SessionSecret string
	CookieSecure  bool
	WebDist       string
	Location      *time.Location
	AmapWebKey    string
}

func Load() (Config, error) {
	loc, err := time.LoadLocation(env("APP_TIMEZONE", "Asia/Shanghai"))
	if err != nil {
		loc = time.FixedZone("CST", 8*60*60)
	}

	cfg := Config{
		ListenAddr:    env("LISTEN_ADDR", ":8080"),
		DatabaseHost:  env("DATABASE_HOST", "database"),
		DatabasePort:  env("DATABASE_PORT", "5432"),
		DatabaseName:  env("DATABASE_NAME", "teslamate"),
		DatabaseUser:  env("DATABASE_USER", "teslamate_ro"),
		DatabasePass:  os.Getenv("DATABASE_PASS"),
		WebPassword:   os.Getenv("WEB_PASSWORD"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		CookieSecure:  envBool("COOKIE_SECURE", false),
		WebDist:       env("WEB_DIST", "./public"),
		Location:      loc,
		AmapWebKey:    env("AMAP_WEB_SERVICE_KEY", ""),
	}

	if strings.TrimSpace(cfg.DatabasePass) == "" {
		return Config{}, fmt.Errorf("DATABASE_PASS is required")
	}
	if strings.TrimSpace(cfg.WebPassword) == "" {
		return Config{}, fmt.Errorf("WEB_PASSWORD is required")
	}
	if len(cfg.SessionSecret) < 32 {
		return Config{}, fmt.Errorf("SESSION_SECRET must be at least 32 characters")
	}

	return cfg, nil
}

func (c Config) DatabaseURL() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DatabaseUser, c.DatabasePass),
		Host:   net.JoinHostPort(c.DatabaseHost, c.DatabasePort),
		Path:   c.DatabaseName,
	}
	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String()
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
