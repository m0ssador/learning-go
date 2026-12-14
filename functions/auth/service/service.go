package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/m0ssador/learning-go/functions/auth/internal/domain"
)

type Tokens interface {
	Issue(userID int64, email, role string) (string, error)
}

type Service interface {
	Register(ctx context.Context, email, password string) (string, error)
	Login(ctx context.Context, email, password string) (string, error)
}

type auth struct {
	users  domain.UserRepository
	tokens Tokens
}

func New(users domain.UserRepository, tokens Tokens) Service {
	return &auth{users: users, tokens: tokens}
}

func (s *auth) Register(ctx context.Context, email, password string) (string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	if err := validatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	user, err := s.users.Create(ctx, email, string(hash))
	if err != nil {
		return "", err
	}
	return s.tokens.Issue(user.ID, user.Email, domain.RoleUser)
}

func (s *auth) Login(ctx context.Context, email, password string) (string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	user, err := s.users.ByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	hash := dummyHash
	if err == nil {
		hash = []byte(user.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || errors.Is(err, domain.ErrNotFound) {
		return "", domain.ErrCredentials
	}
	role := user.Role
	if role == "" {
		role = domain.RoleUser
	}
	return s.tokens.Issue(user.ID, user.Email, role)
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		return "", &domain.ValidationError{Msg: "invalid email"}
	}
	return email, nil
}

func validatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < 8 || len(password) > 72 {
		return &domain.ValidationError{Msg: "password must be 8 to 72 characters"}
	}
	return nil
}

var dummyHash []byte

func init() {
	hash, err := bcrypt.GenerateFromPassword([]byte("dummy-password-not-a-user"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	dummyHash = hash
}
