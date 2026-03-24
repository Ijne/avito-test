package handlers

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/Ijne/avito-test/internal/middlewares"
	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
	"github.com/go-chi/chi/v5"
)

func ListRoomsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	rooms, err := storage.ListRooms(r.Context())
	if err != nil {
		log.Println("Error listing rooms:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	tools.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"rooms": rooms,
	})
}

func CreateRoomHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "admin" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only admin can create rooms")
		return
	}

	var req struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Capacity    *int    `json:"capacity"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if req.Name == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "name is required")
		return
	}

	roomID := tools.GenerateUUID()
	if err := storage.CreateRoom(r.Context(), roomID, req.Name, req.Description, req.Capacity); err != nil {
		log.Println("Error creating room:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error creating room")
		return
	}

	tools.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"room": map[string]interface{}{
			"id":          roomID,
			"name":        req.Name,
			"description": req.Description,
			"capacity":    req.Capacity,
		},
	})
}

func InfoHandler(w http.ResponseWriter, r *http.Request) {
	tools.RespondJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func SetupRoomRoutes(r *chi.Mux) {
	r.Get("/rooms/list", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ListRoomsHandler(w, r)
	}))

	r.Post("/rooms/create", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		CreateRoomHandler(w, r)
	}))
}
