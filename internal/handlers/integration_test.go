package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Ijne/avito-test/internal/middlewares"
	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
	"github.com/go-chi/chi/v5"
)

var (
	testDBInitOnce sync.Once
	testDBReady    bool
)

func setupIntegrationDB(t *testing.T) {
	t.Helper()

	testDBInitOnce.Do(func() {
		pool := storage.GetDB()
		if pool == nil {
			testDBReady = false
			return
		}

		if err := storage.ExecuteMigrations(context.Background()); err != nil {
			t.Fatalf("failed to execute migrations: %v", err)
		}

		ctx := context.Background()
		_, _ = pool.Exec(ctx, "DELETE FROM bookings")
		_, _ = pool.Exec(ctx, "DELETE FROM slots")
		_, _ = pool.Exec(ctx, "DELETE FROM schedules")
		_, _ = pool.Exec(ctx, "DELETE FROM rooms")
		_, _ = pool.Exec(ctx, "DELETE FROM users")

		if err := storage.CreateUser(ctx, tools.AdminUserID, "admin@example.com", "dummy-hash", "admin"); err != nil {
			t.Fatalf("failed to create admin user: %v", err)
		}
		if err := storage.CreateUser(ctx, tools.UserUserID, "user@example.com", "dummy-hash", "user"); err != nil {
			t.Fatalf("failed to create user: %v", err)
		}

		testDBReady = true
	})

	if !testDBReady {
		t.Skip("integration tests skipped: database is not available")
	}
}

func withRouteParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	return req.WithContext(ctx)
}

func TestBookingWorkflow(t *testing.T) {
	setupIntegrationDB(t)

	ctx := context.Background()

	adminToken, err := tools.GenerateDummyToken("admin")
	if err != nil {
		t.Fatalf("Failed to generate admin token: %v", err)
	}

	userToken, err := tools.GenerateDummyToken("user")
	if err != nil {
		t.Fatalf("Failed to generate user token: %v", err)
	}

	t.Run("CreateRoom", func(t *testing.T) {
		body := []byte(`{"name":"Meeting Room 1","description":"A nice meeting room","capacity":10}`)
		req := httptest.NewRequest("POST", "/rooms/create", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		adminCtx := context.WithValue(context.Background(), middlewares.RoleContextKey, "admin")
		adminCtx = context.WithValue(adminCtx, middlewares.UserContextKey, tools.AdminUserID)
		req = req.WithContext(adminCtx)

		w := httptest.NewRecorder()
		CreateRoomHandler(w, req)

		if w.Code != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, w.Code)
		}

		var response map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("failed to decode create room response: %v", err)
		}

		roomData, ok := response["room"].(map[string]interface{})
		if !ok {
			t.Fatalf("room field missing in response: %s", w.Body.String())
		}
		if roomData["name"] != "Meeting Room 1" {
			t.Error("Room name mismatch")
		}
	})

	t.Run("CreateSchedule", func(t *testing.T) {
		roomID := tools.GenerateUUID()
		if err := storage.CreateRoom(ctx, roomID, "Test Room", nil, nil); err != nil {
			t.Fatalf("Failed to create test room: %v", err)
		}

		body := []byte(`{"daysOfWeek":[1,2,3,4,5],"startTime":"09:00","endTime":"17:00"}`)
		req := httptest.NewRequest("POST", "/rooms/"+roomID+"/schedule/create", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		adminCtx := context.WithValue(context.Background(), middlewares.RoleContextKey, "admin")
		adminCtx = context.WithValue(adminCtx, middlewares.UserContextKey, tools.AdminUserID)
		req = req.WithContext(adminCtx)
		req = withRouteParam(req, "roomId", roomID)

		w := httptest.NewRecorder()
		CreateScheduleHandler(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("Expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
		}
	})

	t.Run("CreateBooking", func(t *testing.T) {
		roomID := tools.GenerateUUID()
		if err := storage.CreateRoom(ctx, roomID, "Test Room", nil, nil); err != nil {
			t.Fatalf("Failed to create test room: %v", err)
		}

		now := time.Now().UTC()
		slotStart := now.Add(24 * time.Hour)
		slotEnd := slotStart.Add(30 * time.Minute)
		slotID := tools.GenerateUUID()

		if err := storage.CreateSlot(ctx, slotID, roomID, slotStart, slotEnd); err != nil {
			t.Fatalf("Failed to create slot: %v", err)
		}

		body := []byte(`{"slotId":"` + slotID + `","createConferenceLink":true}`)
		req := httptest.NewRequest("POST", "/bookings/create", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+userToken)
		userCtx := context.WithValue(context.Background(), middlewares.RoleContextKey, "user")
		userCtx = context.WithValue(userCtx, middlewares.UserContextKey, tools.UserUserID)
		req = req.WithContext(userCtx)

		w := httptest.NewRecorder()
		CreateBookingHandler(w, req)

		if w.Code != http.StatusCreated {
			t.Errorf("Expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
		}

		var response map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("failed to decode create booking response: %v", err)
		}

		booking, ok := response["booking"].(map[string]interface{})
		if !ok {
			t.Fatalf("booking field missing in response: %s", w.Body.String())
		}
		if booking["status"] != "active" {
			t.Error("Booking status should be active")
		}
		if booking["conferenceLink"] == nil {
			t.Error("Conference link should be generated")
		}
	})

	t.Run("CancelBooking", func(t *testing.T) {
		roomID := tools.GenerateUUID()
		if err := storage.CreateRoom(ctx, roomID, "Test Room", nil, nil); err != nil {
			t.Fatalf("Failed to create test room: %v", err)
		}

		now := time.Now().UTC()
		slotStart := now.Add(24 * time.Hour)
		slotEnd := slotStart.Add(30 * time.Minute)
		slotID := tools.GenerateUUID()

		if err := storage.CreateSlot(ctx, slotID, roomID, slotStart, slotEnd); err != nil {
			t.Fatalf("Failed to create slot: %v", err)
		}

		bookingID := tools.GenerateUUID()
		if err := storage.CreateBooking(ctx, bookingID, slotID, tools.UserUserID, nil); err != nil {
			t.Fatalf("Failed to create booking: %v", err)
		}

		req := httptest.NewRequest("POST", "/bookings/"+bookingID+"/cancel", nil)
		req.Header.Set("Authorization", "Bearer "+userToken)
		userCtx := context.WithValue(context.Background(), middlewares.RoleContextKey, "user")
		userCtx = context.WithValue(userCtx, middlewares.UserContextKey, tools.UserUserID)
		req = req.WithContext(userCtx)
		req = withRouteParam(req, "bookingId", bookingID)

		w := httptest.NewRecorder()
		CancelBookingHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("failed to decode cancel booking response: %v", err)
		}

		booking, ok := response["booking"].(map[string]interface{})
		if !ok {
			t.Fatalf("booking field missing in response: %s", w.Body.String())
		}
		if booking["status"] != "cancelled" {
			t.Error("Booking status should be cancelled")
		}

		w2 := httptest.NewRecorder()
		CancelBookingHandler(w2, req)

		if w2.Code != http.StatusOK {
			t.Errorf("Expected status %d on second cancel, got %d", http.StatusOK, w2.Code)
		}
	})
}

func TestBookingAdminRestriction(t *testing.T) {
	adminToken, _ := tools.GenerateDummyToken("admin")

	body := []byte(`{"slotId":"any-slot-id"}`)
	req := httptest.NewRequest("POST", "/bookings/create", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	ctx := context.WithValue(context.Background(), middlewares.RoleContextKey, "admin")
	ctx = context.WithValue(ctx, middlewares.UserContextKey, tools.AdminUserID)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	CreateBookingHandler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, w.Code)
	}
}

func TestListBookingsAdminOnly(t *testing.T) {
	userToken, _ := tools.GenerateDummyToken("user")

	req := httptest.NewRequest("GET", "/bookings/list", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	ctx := context.WithValue(context.Background(), middlewares.RoleContextKey, "user")
	ctx = context.WithValue(ctx, middlewares.UserContextKey, tools.UserUserID)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	ListBookingsHandler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, w.Code)
	}
}

func TestListUserBookings(t *testing.T) {
	setupIntegrationDB(t)

	userToken, _ := tools.GenerateDummyToken("user")

	req := httptest.NewRequest("GET", "/bookings/my", nil)
	req.Header.Set("Authorization", "Bearer "+userToken)
	ctx := context.WithValue(context.Background(), middlewares.RoleContextKey, "user")
	ctx = context.WithValue(ctx, middlewares.UserContextKey, tools.UserUserID)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	ListUserBookingsHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}
}
