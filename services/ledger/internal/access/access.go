package access

import (
	"context"
	"errors"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

var ErrUnauthenticated = errors.New("unauthorized")

type Actor struct {
	UserID int64
	Admin  bool
}

type ctxKey struct{}

func NewContext(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, ctxKey{}, actor)
}

func From(ctx context.Context) (Actor, error) {
	actor, ok := ctx.Value(ctxKey{}).(Actor)
	if !ok || actor.UserID <= 0 {
		return Actor{}, ErrUnauthenticated
	}
	return actor, nil
}
