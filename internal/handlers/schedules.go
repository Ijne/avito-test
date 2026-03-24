package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Ijne/avito-test/internal/middlewares"
	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
	"github.com/go-chi/chi/v5"
)

func CreateScheduleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		tools.RespondError(w, http.StatusMethodNotAllowed, "INVALID_REQUEST", "method not allowed")
		return
	}

	role, ok := r.Context().Value(middlewares.RoleContextKey).(string)
	if !ok || role != "admin" {
		tools.RespondError(w, http.StatusForbidden, "FORBIDDEN", "only admin can create schedules")
		return
	}

	roomID := chi.URLParam(r, "roomId")
	if roomID == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "roomId is required")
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

	exists, err := storage.ScheduleExists(r.Context(), roomID)
	if err != nil {
		log.Println("Error checking schedule:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if exists {
		tools.RespondError(w, http.StatusConflict, "SCHEDULE_EXISTS", "schedule for this room already exists and cannot be changed")
		return
	}

	var req struct {
		DaysOfWeek []int  `json:"daysOfWeek"`
		StartTime  string `json:"startTime"`
		EndTime    string `json:"endTime"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("Error decoding request:", err)
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	if len(req.DaysOfWeek) == 0 {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "daysOfWeek must not be empty")
		return
	}

	for _, day := range req.DaysOfWeek {
		if day < 1 || day > 7 {
			tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "daysOfWeek values must be between 1 and 7")
			return
		}
	}

	if req.StartTime == "" || req.EndTime == "" {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "startTime and endTime are required")
		return
	}

	if !isValidTimeFormat(req.StartTime) || !isValidTimeFormat(req.EndTime) {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "time must be in HH:MM format")
		return
	}

	startMinutes, endMinutes := minutesOfDay(req.StartTime), minutesOfDay(req.EndTime)
	if endMinutes <= startMinutes {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "endTime must be greater than startTime")
		return
	}
	if (endMinutes-startMinutes)%30 != 0 {
		tools.RespondError(w, http.StatusBadRequest, "INVALID_REQUEST", "time range must align to 30-minute slots")
		return
	}

	scheduleID := tools.GenerateUUID()
	if err := storage.CreateSchedule(r.Context(), scheduleID, roomID, req.DaysOfWeek, req.StartTime, req.EndTime); err != nil {
		log.Println("Error creating schedule:", err)
		tools.RespondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "error creating schedule")
		return
	}

	generateSlotsForSchedule(roomID, req.DaysOfWeek, req.StartTime, req.EndTime)

	tools.RespondJSON(w, http.StatusCreated, map[string]interface{}{
		"schedule": map[string]interface{}{
			"id":         scheduleID,
			"roomId":     roomID,
			"daysOfWeek": req.DaysOfWeek,
			"startTime":  req.StartTime,
			"endTime":    req.EndTime,
		},
	})
}

func isValidTimeFormat(t string) bool {
	parts := strings.Split(t, ":")
	if len(parts) != 2 {
		return false
	}

	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return false
	}

	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return false
	}

	return true
}

func minutesOfDay(t string) int {
	parts := strings.Split(t, ":")
	hour, _ := strconv.Atoi(parts[0])
	minute, _ := strconv.Atoi(parts[1])
	return hour*60 + minute
}

func generateSlotsForSchedule(roomID string, daysOfWeek []int, startTime, endTime string) {
	startParts := strings.Split(startTime, ":")
	startHour, _ := strconv.Atoi(startParts[0])
	startMin, _ := strconv.Atoi(startParts[1])

	endParts := strings.Split(endTime, ":")
	endHour, _ := strconv.Atoi(endParts[0])
	endMin, _ := strconv.Atoi(endParts[1])

	ctx := context.Background()
	now := time.Now().UTC()
	daysToGenerate := 180

	for daysAdded := 0; daysAdded < daysToGenerate; daysAdded++ {
		currentDate := now.AddDate(0, 0, daysAdded)
		currentDayOfWeek := int(currentDate.Weekday())
		if currentDayOfWeek == 0 {
			currentDayOfWeek = 7
		}

		isDayInSchedule := false
		for _, day := range daysOfWeek {
			if day == currentDayOfWeek {
				isDayInSchedule = true
				break
			}
		}

		if !isDayInSchedule {
			continue
		}

		currentTime := time.Date(currentDate.Year(), currentDate.Month(), currentDate.Day(), startHour, startMin, 0, 0, time.UTC)
		slotEndTime := time.Date(currentDate.Year(), currentDate.Month(), currentDate.Day(), endHour, endMin, 0, 0, time.UTC)

		for currentTime.Before(slotEndTime) {
			slotEnd := currentTime.Add(30 * time.Minute)
			if slotEnd.After(slotEndTime) {
				break
			}

			slotID := tools.GenerateUUID()
			if err := storage.CreateSlot(ctx, slotID, roomID, currentTime, slotEnd); err != nil {
				log.Println("Error creating slot:", err)
			}

			currentTime = slotEnd
		}
	}
}
