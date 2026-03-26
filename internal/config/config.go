package config

import (
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Server  ServerConfig
	DB      DBConfig
	S3      S3Config
	OIDC    OIDCConfig
	JWT     JWTConfig
	Log     LogConfig
	MCP     MCPConfig
}

type ServerConfig struct {
	Host            string        `env:"SIMPLEDMS_SERVER_HOST" envDefault:"0.0.0.0"`
	Port            string        `env:"SIMPLEDMS_SERVER_PORT" envDefault:"8080"`
	MetricsPort     string        `env:"SIMPLEDMS_SERVER_METRICS_PORT" envDefault:"9090"`
	ReadTimeout     time.Duration `env:"SIMPLEDMS_SERVER_READ_TIMEOUT" envDefault:"30s"`
	WriteTimeout    time.Duration `env:"SIMPLEDMS_SERVER_WRITE_TIMEOUT" envDefault:"30s"`
	ShutdownTimeout time.Duration `env:"SIMPLEDMS_SERVER_SHUTDOWN_TIMEOUT" envDefault:"15s"`
}

type DBConfig struct {
	Host     string `env:"SIMPLEDMS_DB_HOST" envDefault:"localhost"`
	Port     string `env:"SIMPLEDMS_DB_PORT" envDefault:"5432"`
	Name     string `env:"SIMPLEDMS_DB_NAME" envDefault:"simple_dms"`
	User     string `env:"SIMPLEDMS_DB_USER" envDefault:"simpledms"`
	Password string `env:"SIMPLEDMS_DB_PASSWORD" envDefault:"localdev"`
	SSLMode  string `env:"SIMPLEDMS_DB_SSL_MODE" envDefault:"disable"`
	MaxConns int32  `env:"SIMPLEDMS_DB_MAX_CONNS" envDefault:"25"`
}

func (c DBConfig) DSN() string {
	return "postgres://" + c.User + ":" + c.Password + "@" + c.Host + ":" + c.Port + "/" + c.Name + "?sslmode=" + c.SSLMode
}

type S3Config struct {
	Endpoint     string `env:"SIMPLEDMS_S3_ENDPOINT" envDefault:"http://localhost:9000"`
	Region       string `env:"SIMPLEDMS_S3_REGION" envDefault:"us-east-1"`
	Bucket       string `env:"SIMPLEDMS_S3_BUCKET" envDefault:"simple-dms-documents"`
	AccessKey    string `env:"SIMPLEDMS_S3_ACCESS_KEY"`
	SecretKey    string `env:"SIMPLEDMS_S3_SECRET_KEY"`
	UsePathStyle bool   `env:"SIMPLEDMS_S3_USE_PATH_STYLE" envDefault:"true"`
}

type OIDCConfig struct {
	IssuerURL    string `env:"SIMPLEDMS_OIDC_ISSUER_URL"`
	ClientID     string `env:"SIMPLEDMS_OIDC_CLIENT_ID"`
	ClientSecret string `env:"SIMPLEDMS_OIDC_CLIENT_SECRET"`
	RedirectURL  string `env:"SIMPLEDMS_OIDC_REDIRECT_URL"`
	GroupsClaim  string `env:"SIMPLEDMS_OIDC_GROUPS_CLAIM" envDefault:"groups"`
}

type JWTConfig struct {
	Secret string        `env:"SIMPLEDMS_JWT_SECRET" envDefault:"dev-secret-change-me"`
	Expiry time.Duration `env:"SIMPLEDMS_JWT_EXPIRY" envDefault:"1h"`
}

type LogConfig struct {
	Level  string `env:"SIMPLEDMS_LOG_LEVEL" envDefault:"info"`
	Format string `env:"SIMPLEDMS_LOG_FORMAT" envDefault:"json"`
}

type MCPConfig struct {
	Enabled bool   `env:"SIMPLEDMS_MCP_ENABLED" envDefault:"true"`
	Path    string `env:"SIMPLEDMS_MCP_PATH" envDefault:"/mcp"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
