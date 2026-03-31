package config

import (
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv  string `env:"APP_ENV" envDefault:"dev"`
	AppName string `env:"APP_NAME" envDefault:"task-management-backend"`

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8080"`

	DatabaseURL string `env:"DATABASE_URL,required"`

	JWTIssuer    string        `env:"JWT_ISSUER" envDefault:"task-management-backend"`
	JWTAccessTTL time.Duration `env:"JWT_ACCESS_TTL" envDefault:"640m"`
	JWTSecret    string        `env:"JWT_SECRET,required"`

	RateLimitMax    int           `env:"RATE_LIMIT_MAX" envDefault:"300"`
	RateLimitWindow time.Duration `env:"RATE_LIMIT_WINDOW" envDefault:"60s"`

	SMTPHost     string `env:"SMTP_HOST" envDefault:"localhost"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"1025"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	SMTPFrom     string `env:"SMTP_FROM" envDefault:"noreply@task-management.local"`

	AppPublicURL string `env:"APP_PUBLIC_URL" envDefault:"http://localhost:8080"`
}

func Load() (Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
