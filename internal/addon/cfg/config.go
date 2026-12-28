package cfg

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Deploy bool   `env:"DEPLOY,required,notEmpty"`
	Domain string `env:"DOMAIN"`

	Auth AuthCfg

	PostgresDB DBCfg `envPrefix:"POSTGRES_"`

	//Endpoint string `env:"ENDPOINT,required,notEmpty"`
	//Region   string `env:"REGION,required,notEmpty"`

	//Global BucketCfg `envPrefix:"GLOBAL_"`
	//Photos BucketCfg `envPrefix:"PHOTOS_"`

	//admin
	AdminEmail    string `env:"ADMIN_EMAIL"`
	AdminPassword string `env:"ADMIN_PASSWORD"`
}

type DBCfg struct {
	Host     string `env:"HOST"`
	User     string `env:"USER"`
	Password string `env:"PASSWORD"`
	DB       string `env:"DB"`
}

type AuthCfg struct {
	JwtSecret           string        `env:"JWT_SECRET,required,notEmpty"`
	ExpiredRefreshToken time.Duration `env:"EXPIRED_REFRESH_TOKEN" envDefault:"14"` // в днях
	ExpiredAccessToken  time.Duration `env:"EXPIRED_ACCESS_TOKEN" envDefault:"15"`  // в минутах
}

type BucketCfg struct {
	AccessKey string `env:"ACCESS_KEY,required,notEmpty"`
	SecretKey string `env:"SECRET_KEY,required,notEmpty"`
	Bucket    string `env:"BUCKET,required,notEmpty"`
}

// Init возвращает конфиг
func Init() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}
	if len(cfg.Auth.JwtSecret) < 64 {
		return Config{}, errors.New("JWT secret too short")
	}
	return cfg, nil
}

type Role string

var (
	Admin Role = "admin"
	User  Role = "user"
)

func (r Role) IsValid() bool {
	switch r {
	case Admin, User:
		return true
	default:
		return false
	}
}
