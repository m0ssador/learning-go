package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	authv1 "github.com/m0ssador/learning-go/functions/gateway/auth/v1"
)

func TestAuthHTTP(t *testing.T) {
	client := newAuthServer(t, &fakeAuth{
		register: func(_ context.Context, req *authv1.RegisterRequest) (*authv1.TokenResponse, error) {
			if req.GetEmail() == "taken@example.com" {
				return nil, status.Error(codes.AlreadyExists, "email already registered")
			}
			if req.GetPassword() == "short" {
				return nil, status.Error(codes.InvalidArgument, "password must be 8 to 72 characters")
			}
			return &authv1.TokenResponse{Token: "issued"}, nil
		},
		login: func(context.Context, *authv1.LoginRequest) (*authv1.TokenResponse, error) {
			return nil, status.Error(codes.Unauthenticated, "invalid credentials")
		},
	})
	h := NewAuth(client)

	rr := postAPI(t, h.Register, "/api/auth/register", `{"email":"ada@example.com","password":"password1"}`)
	if rr.Code != http.StatusCreated {
		t.Fatalf("register %d %s", rr.Code, rr.Body.String())
	}
	var body tokenResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil || body.Token != "issued" {
		t.Fatalf("body %s err %v", rr.Body.String(), err)
	}

	rr = postAPI(t, h.Register, "/api/auth/register", `{"email":"taken@example.com","password":"password1"}`)
	assertAPIError(t, rr, http.StatusConflict, "email already registered")

	rr = postAPI(t, h.Register, "/api/auth/register", `{`)
	assertAPIError(t, rr, http.StatusBadRequest, "invalid json")

	rr = postAPI(t, h.Login, "/api/auth/login", `{"email":"ada@example.com","password":"wrong-password"}`)
	assertAPIError(t, rr, http.StatusUnauthorized, "invalid credentials")
}

func TestRequireJWT(t *testing.T) {
	secret := []byte("test-secret")
	var got int64
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserID(r.Context())
		if !ok {
			t.Fatal("user id missing")
		}
		got = id
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequireJWT(secret)(next)

	req := httptest.NewRequest(http.MethodGet, "/api/transactions", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	assertAPIError(t, rr, http.StatusUnauthorized, "unauthorized")

	req = httptest.NewRequest(http.MethodGet, "/api/transactions", nil)
	req.Header.Set("Authorization", "Bearer not-a-token")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	assertAPIError(t, rr, http.StatusUnauthorized, "unauthorized")

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Email: "ada@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "4",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent || got != 4 {
		t.Fatalf("status %d id %d", rr.Code, got)
	}
}

func newAuthServer(t *testing.T, fake *fakeAuth) authv1.AuthServiceClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	authv1.RegisterAuthServiceServer(gs, fake)
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return authv1.NewAuthServiceClient(conn)
}

type fakeAuth struct {
	authv1.UnimplementedAuthServiceServer
	register func(context.Context, *authv1.RegisterRequest) (*authv1.TokenResponse, error)
	login    func(context.Context, *authv1.LoginRequest) (*authv1.TokenResponse, error)
}

func (f *fakeAuth) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.TokenResponse, error) {
	return f.register(ctx, req)
}

func (f *fakeAuth) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.TokenResponse, error) {
	return f.login(ctx, req)
}
