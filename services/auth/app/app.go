package app

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/m0ssador/learning-go/functions/auth/internal/db"
	"github.com/m0ssador/learning-go/functions/auth/internal/repository/pg"
	"github.com/m0ssador/learning-go/functions/auth/internal/token"
	"github.com/m0ssador/learning-go/functions/auth/service"
)

func New(ctx context.Context) (service.Service, func() error, error) {
	opened, err := db.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	issuer, err := issuerFromEnv()
	if err != nil {
		_ = opened.Close()
		return nil, nil, err
	}
	log.Printf("подключение к PostgreSQL установлено")
	svc := service.New(pg.NewUserRepository(opened), issuer)
	return svc, opened.Close, nil
}

func issuerFromEnv() (*token.Issuer, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, errors.New("JWT_SECRET пуст")
	}
	ttl := 24 * time.Hour
	if raw := os.Getenv("JWT_TTL"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			return nil, errors.New("JWT_TTL не разобран")
		}
		ttl = parsed
	}
	return token.New([]byte(secret), ttl), nil
}
