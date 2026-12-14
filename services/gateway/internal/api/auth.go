package api

import (
	"encoding/json"
	"net/http"

	authv1 "github.com/m0ssador/learning-go/functions/gateway/auth/v1"
)

type AuthHandler struct {
	client authv1.AuthServiceClient
}

func NewAuth(client authv1.AuthServiceClient) *AuthHandler {
	return &AuthHandler{client: client}
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token string `json:"token"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req credentials
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	resp, err := h.client.Register(r.Context(), &authv1.RegisterRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeRPCError(w, err, "register")
		return
	}
	writeJSON(w, http.StatusCreated, tokenResponse{Token: resp.GetToken()})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req credentials
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	resp, err := h.client.Login(r.Context(), &authv1.LoginRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeRPCError(w, err, "login")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{Token: resp.GetToken()})
}
