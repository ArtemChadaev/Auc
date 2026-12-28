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

	DB DBCfg

	//Endpoint string `env:"ENDPOINT,required,notEmpty"`
	//Region   string `env:"REGION,required,notEmpty"`

	//Global BucketCfg `envPrefix:"GLOBAL_"`
	//Photos BucketCfg `envPrefix:"PHOTOS_"`

	//admin
	AdminEmail    string `env:"ADMIN_EMAIL" envDefault:"1chadaevartem030806@gmail.com"`
	AdminPassword string `env:"ADMIN_PASSWORD" envDefault:"admin"`
}

type DBCfg struct {
	HostDB     string `env:"HOST_DB" envDefault:"localhost"`
	NameDB     string `env:"NAME_DB"`
	PasswordDB string `env:"PASSWORD_DB"`
	PortDB     string `env:"PORT_DB" envDefault:"5432"`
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
