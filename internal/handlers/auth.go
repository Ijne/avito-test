package handlers

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
)

func DummyLoginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	var req struct {
		Role string `json:"role"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if req.Role != "admin" && req.Role != "user" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "role must be 'admin' or 'user'")
		return
	}

	token, err := tools.GenerateDummyToken(req.Role)
	if err != nil {
		log.Println("Error generating token:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error generating token")
		return
	}

	tools.RespondJSON(w, http.StatusOK, map[string]string{
		"token": token,
	})
}

func RegisterHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if req.Email == "" || req.Password == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "email and password are required")
		return
	}

	if req.Role == "" {
		req.Role = "user"
	}

	if req.Role != "admin" && req.Role != "user" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "role must be 'admin' or 'user'")
		return
	}

	userID := tools.GenerateUUID()

	if err := storage.CreateUser(r.Context(), userID, req.Email, req.Password, req.Role); err != nil {
		log.Println("Error creating user:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "email already exists")
		return
	}

	tools.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"user": map[string]interface{}{
			"id":    userID,
			"email": req.Email,
			"role":  req.Role,
		},
	})
}

func LoginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if req.Email == "" || req.Password == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "email and password are required")
		return
	}

	user, err := storage.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		log.Println("Error retrieving user:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if user == nil {
		tools.RespondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid email or password")
		return
	}

	if user["password"] != req.Password {
		tools.RespondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid email or password")
		return
	}

	token, err := tools.GenerateToken(user["id"].(string), user["role"].(string))
	if err != nil {
		log.Println("Error generating token:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error generating token")
		return
	}

	tools.RespondJSON(w, http.StatusOK, map[string]string{
		"token": token,
	})
}
