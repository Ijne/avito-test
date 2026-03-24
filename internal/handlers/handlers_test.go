package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDummyLoginHandler_ValidRole(t *testing.T) {
	tests := []struct {
		name   string
		role   string
		status int
	}{
		{"admin login", "admin", http.StatusOK},
		{"user login", "user", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(`{"role":"` + tt.role + `"}`)
			req := httptest.NewRequest("POST", "/dummyLogin", bytes.NewReader(body))
			w := httptest.NewRecorder()

			DummyLoginHandler(w, req)

			if w.Code != tt.status {
				t.Errorf("Expected status %d, got %d", tt.status, w.Code)
			}

			var response map[string]string
			json.NewDecoder(w.Body).Decode(&response)

			if response["token"] == "" {
				t.Error("Expected non-empty token in response")
			}
		})
	}
}

func TestDummyLoginHandler_InvalidRole(t *testing.T) {
	body := []byte(`{"role":"invalid"}`)
	req := httptest.NewRequest("POST", "/dummyLogin", bytes.NewReader(body))
	w := httptest.NewRecorder()

	DummyLoginHandler(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestDummyLoginHandler_InvalidMethod(t *testing.T) {
	req := httptest.NewRequest("GET", "/dummyLogin", nil)
	w := httptest.NewRecorder()

	DummyLoginHandler(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d", http.StatusMethodNotAllowed, w.Code)
	}
}

func TestInfoHandler(t *testing.T) {
	req := httptest.NewRequest("GET", "/_info", nil)
	w := httptest.NewRecorder()

	InfoHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}

	var response map[string]string
	json.NewDecoder(w.Body).Decode(&response)

	if response["status"] != "ok" {
		t.Errorf("Expected status 'ok', got '%s'", response["status"])
	}
}

func TestListRoomsHandler_InvalidMethod(t *testing.T) {
	req := httptest.NewRequest("POST", "/rooms/list", nil)
	req = req.WithContext(context.WithValue(context.Background(), "user_id", "test-user"))
	w := httptest.NewRecorder()

	ListRoomsHandler(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d", http.StatusMethodNotAllowed, w.Code)
	}
}

func TestCreateRoomHandler_OnlyAdmin(t *testing.T) {
	body := []byte(`{"name":"Test Room"}`)
	req := httptest.NewRequest("POST", "/rooms/create", bytes.NewReader(body))
	ctx := context.WithValue(context.Background(), "role", "user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	CreateRoomHandler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status %d, got %d", http.StatusForbidden, w.Code)
	}
}

func TestParsePageParam(t *testing.T) {
	tests := []struct {
		name   string
		param  string
		want   int
		wantErr bool
	}{
		{"valid param", "10", 10, false},
		{"zero", "0", 0, false},
		{"invalid", "abc", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePageParam(tt.param)
			if (err != nil) != tt.wantErr {
				t.Errorf("parsePageParam() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want && !tt.wantErr {
				t.Errorf("parsePageParam() = %v, want %v", got, tt.want)
			}
		})
	}
}
