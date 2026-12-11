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
	ListenAddr   string
	DatabaseHost string
	DatabasePort string
	DatabaseName string
	DatabaseUser string
	DatabasePass string
	SentryDBPath string
	MQTTHost     string
	MQTTPort     string
	MQTTUsername string
	MQTTPassword string
	WebDist      string
	Location     *time.Location
	AmapWebKey   string
}

func Load() (Config, error) {
	loc, err := time.LoadLocation(env("APP_TIMEZONE", "Asia/Shanghai"))
	if err != nil {
		loc = time.FixedZone("CST", 8*60*60)
	}

	cfg := Config{
		ListenAddr:   env("LISTEN_ADDR", ":8080"),
		DatabaseHost: env("DATABASE_HOST", "database"),
		DatabasePort: env("DATABASE_PORT", "5432"),
		DatabaseName: env("DATABASE_NAME", "teslamate"),
		DatabaseUser: env("DATABASE_USER", "teslamate_ro"),
		DatabasePass: os.Getenv("DATABASE_PASS"),
		SentryDBPath: env("SENTRY_DB_PATH", ""),
		MQTTHost:     env("MQTT_HOST", "mosquitto"),
		MQTTPort:     env("MQTT_PORT", "1883"),
		MQTTUsername: os.Getenv("MQTT_USERNAME"),
		MQTTPassword: os.Getenv("MQTT_PASSWORD"),
		WebDist:      env("WEB_DIST", "./public"),
		Location:     loc,
		AmapWebKey:   env("AMAP_WEB_SERVICE_KEY", ""),
	}

	if strings.TrimSpace(cfg.DatabasePass) == "" {
		return Config{}, fmt.Errorf("DATABASE_PASS is required")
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
