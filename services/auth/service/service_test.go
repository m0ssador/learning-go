package service

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/m0ssador/learning-go/functions/auth/internal/domain"
)

func TestRegisterAndLogin(t *testing.T) {
	users := &memUsers{}
	svc := New(users, stubTokens{})

	token, err := svc.Register(context.Background(), "Ada@Example.com", "password1")
	if err != nil || token != "1:ada@example.com" {
		t.Fatalf("register token %q err %v", token, err)
	}

	_, err = svc.Register(context.Background(), "ada@example.com", "password1")
	if err != domain.ErrEmailTaken {
		t.Fatalf("duplicate err %v", err)
	}

	_, err = svc.Register(context.Background(), "no-at", "password1")
	var invalid *domain.ValidationError
	if !asValidation(err, &invalid) || invalid.Msg != "invalid email" {
		t.Fatalf("email err %v", err)
	}

	_, err = svc.Register(context.Background(), "a@b.c", "short")
	if !asValidation(err, &invalid) || invalid.Msg != "password must be 8 to 72 characters" {
		t.Fatalf("password err %v", err)
	}

	token, err = svc.Login(context.Background(), "ada@example.com", "password1")
	if err != nil || token != "1:ada@example.com" {
		t.Fatalf("login token %q err %v", token, err)
	}

	_, err = svc.Login(context.Background(), "ada@example.com", "wrong-password")
	if err != domain.ErrCredentials {
		t.Fatalf("bad password err %v", err)
	}

	_, err = svc.Login(context.Background(), "missing@example.com", "password1")
	if err != domain.ErrCredentials {
		t.Fatalf("missing err %v", err)
	}
}

func asValidation(err error, target **domain.ValidationError) bool {
	ok := false
	if err != nil {
		v, is := err.(*domain.ValidationError)
		if is {
			*target = v
			ok = true
		}
	}
	return ok
}

type stubTokens struct{}

func (stubTokens) Issue(userID int64, email, role string) (string, error) {
	return strconv.FormatInt(userID, 10) + ":" + email, nil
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
	user := domain.User{ID: m.next, Email: email, PasswordHash: passwordHash, Role: domain.RoleUser}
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
