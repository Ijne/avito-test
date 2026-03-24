package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/Ijne/avito-test/internal/middlewares"
	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
	"github.com/go-chi/chi/v5"
)

func CreateBookingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "user" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only user can create bookings")
		return
	}

	userID, ok := r.Context().Value(middlewares.UserContextKey).(string)
	if !ok {
		tools.RespondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user id not found in token")
		return
	}

	var req struct {
		SlotID               string `json:"slotId"`
		CreateConferenceLink *bool  `json:"createConferenceLink"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if req.SlotID == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "slotId is required")
		return
	}

	slot, err := storage.GetSlot(r.Context(), req.SlotID)
	if err != nil {
		log.Println("Error getting slot:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if slot == nil {
		tools.RespondError(w, http.StatusNotFound, "SLOT_NOT_FOUND", "slot not found")
		return
	}

	slotStart := slot["start"].(time.Time)
	if slotStart.Before(time.Now().UTC()) {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "cannot book a slot in the past")
		return
	}

	booked, err := storage.SlotIsBooked(r.Context(), req.SlotID)
	if err != nil {
		log.Println("Error checking slot booking:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if booked {
		tools.RespondError(w, http.StatusConflict, "SLOT_ALREADY_BOOKED", "slot is already booked")
		return
	}

	var conferenceLink *string
	if req.CreateConferenceLink != nil && *req.CreateConferenceLink {
		link := generateConferenceLink(req.SlotID)
		conferenceLink = &link
	}

	bookingID := tools.GenerateUUID()
	if err := storage.CreateBooking(r.Context(), bookingID, req.SlotID, userID, conferenceLink); err != nil {
		if err == storage.ErrSlotAlreadyBooked {
			tools.RespondError(w, http.StatusConflict, "SLOT_ALREADY_BOOKED", "slot is already booked")
			return
		}
		log.Println("Error creating booking:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error creating booking")
		return
	}

	tools.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"booking": map[string]interface{}{
			"id":             bookingID,
			"slotId":         req.SlotID,
			"userId":         userID,
			"status":         "active",
			"conferenceLink": conferenceLink,
			"createdAt":      time.Now().UTC(),
		},
	})
}

func CancelBookingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "user" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only user can cancel bookings")
		return
	}

	userID, ok := r.Context().Value(middlewares.UserContextKey).(string)
	if !ok {
		tools.RespondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user id not found in token")
		return
	}

	bookingID := chi.URLParam(r, "bookingId")
	if bookingID == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "bookingId is required")
		return
	}

	booking, err := storage.GetBooking(r.Context(), bookingID)
	if err != nil {
		log.Println("Error getting booking:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if booking == nil {
		tools.RespondError(w, http.StatusNotFound, "BOOKING_NOT_FOUND", "booking not found")
		return
	}

	if booking["userId"] != userID {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "cannot cancel another user's booking")
		return
	}

	if err := storage.CancelBooking(r.Context(), bookingID); err != nil {
		log.Println("Error cancelling booking:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error cancelling booking")
		return
	}

	updatedBooking, err := storage.GetBooking(r.Context(), bookingID)
	if err != nil {
		log.Println("Error getting booking:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	tools.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"booking": updatedBooking,
	})
}

func ListBookingsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "admin" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only admin can list all bookings")
		return
	}

	page := 1
	pageSize := 20

	if pageStr := r.URL.Query().Get("page"); pageStr != "" {
		if p, err := parsePageParam(pageStr); err == nil && p > 0 {
			page = p
		} else {
			tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid page parameter")
			return
		}
	}

	if pageSizeStr := r.URL.Query().Get("pageSize"); pageSizeStr != "" {
		if ps, err := parsePageParam(pageSizeStr); err == nil && ps > 0 && ps <= 100 {
			pageSize = ps
		} else {
			tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid pageSize parameter, max is 100")
			return
		}
	}

	bookings, total, err := storage.ListBookings(r.Context(), page, pageSize)
	if err != nil {
		log.Println("Error listing bookings:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if bookings == nil {
		bookings = []map[string]interface{}{}
	}

	tools.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"bookings": bookings,
		"pagination": map[string]int{
			"page":     page,
			"pageSize": pageSize,
			"total":    total,
		},
	})
}

func ListUserBookingsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "user" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only user can list own bookings")
		return
	}

	userID, ok := r.Context().Value(middlewares.UserContextKey).(string)
	if !ok {
		tools.RespondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "user id not found in token")
		return
	}

	bookings, err := storage.ListUserBookings(r.Context(), userID)
	if err != nil {
		log.Println("Error listing user bookings:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if bookings == nil {
		bookings = []map[string]interface{}{}
	}

	tools.RespondJSON(w, http.StatusOK, map[string]interface{}{
		"bookings": bookings,
	})
}

func parsePageParam(param string) (int, error) {
	page, err := strconv.Atoi(param)
	return page, err
}

func generateConferenceLink(slotID string) string {
	return "https://conference.example.com/room/" + slotID
}
