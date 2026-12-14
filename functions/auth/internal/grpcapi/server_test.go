package grpcapi

import (
	"context"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/m0ssador/learning-go/functions/auth/auth/v1"
	"github.com/m0ssador/learning-go/functions/auth/internal/domain"
	"github.com/m0ssador/learning-go/functions/auth/internal/token"
	"github.com/m0ssador/learning-go/functions/auth/service"
)

func TestStatusMapping(t *testing.T) {
	secret := []byte("test-secret")
	srv := New(service.New(&memUsers{}, token.New(secret, time.Hour)))

	resp, err := srv.Register(context.Background(), &authv1.RegisterRequest{
		Email: "ada@example.com", Password: "password1",
	})
	if err != nil {
		t.Fatal(err)
	}
	id, err := token.Parse(resp.GetToken(), secret)
	if err != nil || id == 0 {
		t.Fatalf("token id %d err %v", id, err)
	}

	_, err = srv.Register(context.Background(), &authv1.RegisterRequest{
		Email: "ada@example.com", Password: "password1",
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("duplicate %v", err)
	}

	_, err = srv.Register(context.Background(), &authv1.RegisterRequest{
		Email: "ada@example.com", Password: "short",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("short %v", err)
	}

	_, err = srv.Login(context.Background(), &authv1.LoginRequest{
		Email: "ada@example.com", Password: "wrong-password",
	})
	if status.Code(err) != codes.Unauthenticated || status.Convert(err).Message() != "invalid credentials" {
		t.Fatalf("login %v", err)
	}

	logged, err := srv.Login(context.Background(), &authv1.LoginRequest{
		Email: "Ada@Example.com", Password: "password1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := token.Parse(logged.GetToken(), secret); err != nil {
		t.Fatal(err)
	}
}

type memUsers struct {
	mu    sync.Mutex
	items map[string]domain.User
	next  int64
}

func (m *memUsers) Create(_ context.Context, email, passwordHash string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = map[string]domain.User{}
	}
	if _, ok := m.items[email]; ok {
		return domain.User{}, domain.ErrEmailTaken
	}
	m.next++
	user := domain.User{ID: m.next, Email: email, PasswordHash: passwordHash}
	m.items[email] = user
	return user, nil
}

func (m *memUsers) ByEmail(_ context.Context, email string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.items[email]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}
