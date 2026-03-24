package handlers

import (
	"log"
	"net/http"
	"time"

	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
	"github.com/go-chi/chi/v5"
)

func ListSlotsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	roomID := chi.URLParam(r, "roomId")
	if roomID == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "roomId is required")
		return
	}

	dateStr := r.URL.Query().Get("date")
	if dateStr == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "date parameter is required")
		return
	}

	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid date format, use YYYY-MM-DD")
		return
	}

	room, err := storage.GetRoom(r.Context(), roomID)
	if err != nil {
		log.Println("Error getting room:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if room == nil {
		tools.RespondError(w, http.StatusNotFound, "ROOM_NOT_FOUND", "room not found")
		return
	}

	slots, err := storage.ListAvailableSlots(r.Context(), roomID, date)
	if err != nil {
		log.Println("Error listing slots:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if slots == nil {
		slots = []map[string]interface{}{}
	}

	tools.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"slots": slots,
	})
}
