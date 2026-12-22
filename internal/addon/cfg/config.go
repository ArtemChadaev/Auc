package cfg

import (
	"github.com/caarlos0/env/v11"
)

type config struct {
	Deploy bool   `env:"DEPLOY,required,notEmpty"`
	Domain string `env:"DOMAIN" default:"test.com"`

	DailyUploadLimit   int `env:"DAILY_UPLOAD_LIMIT" envDefault:"1"`
	DailyDownloadLimit int `env:"DAILY_DOWNLOAD_LIMIT" envDefault:"1"`

	HostValkey     string `env:"HOST_VALKEY" envDefault:"localhost"`
	PasswordValkey string `env:"PASSWORD_VALKEY"`
	PortValkey     string `env:"PORT_VALKEY"`

	JwtSecret           string `env:"JWT_SECRET,required,notEmpty"`
	ExpiredRefreshToken int64  `env:"EXPIRED_REFRESH_TOKEN" envDefault:"14"` // в днях
	ExpiredAccessToken  int64  `env:"EXPIRED_ACCESS_TOKEN" envDefault:"15"`  // в минутах

	// Postgres
	HostDB     string `env:"HOST_DB" envDefault:"localhost"`
	NameDB     string `env:"NAME_DB"`
	PasswordDB string `env:"PASSWORD_DB"`
	PortDB     string `env:"PORT_DB" envDefault:"5432"`

	Endpoint string `env:"ENDPOINT,required,notEmpty"`
	Region   string `env:"REGION,required,notEmpty"`
	// global Для сервера чисто, не для пользователей (хранение item и т.д., без доступа)
	GlobalAccessKey string `env:"GLOBAL_ACCESS_KEY,required,notEmpty"`
	GlobalSecretKey string `env:"GLOBAL_SECRET_KEY,required,notEmpty"`
	GlobalBucket    string `env:"GLOBAL_BUCKET,required,notEmpty"`
	// photos
	PhotosAucAccessKey string `env:"PHOTOS_ACCESS_KEY,required,notEmpty"`
	PhotosSecretKey    string `env:"PHOTOS_SECRET_KEY,required,notEmpty"`
	PhotosBucket       string `env:"PHOTOS_BUCKET,required,notEmpty"`

	//admin
	AdminEmail    string `env:"ADMIN_EMAIL" envDefault:"1chadaevartem030806@gmail.com"`
	AdminPassword string `env:"ADMIN_PASSWORD" envDefault:"admin"`
}

// Cfg Общий конфиг всего приложения
var Cfg *config

// Init Присвоение Cfg конфигурации из env или дефолтные значения
func Init() error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return err
	}
	if !cfg.Deploy {
		cfg.DailyUploadLimit = 0
		cfg.DailyDownloadLimit = 0
	}
	Cfg = &cfg
	return nil
}
