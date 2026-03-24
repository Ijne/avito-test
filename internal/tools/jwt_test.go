package tools

import (
	"testing"
)

func TestGenerateDummyToken(t *testing.T) {
	tests := []struct {
		name    string
		role    string
		wantErr bool
	}{
		{"admin token", "admin", false},
		{"user token", "user", false},
		{"invalid role", "invalid", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := GenerateDummyToken(tt.role)
			if (err != nil) != tt.wantErr {
				t.Errorf("GenerateDummyToken() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && token == "" {
				t.Error("Expected non-empty token")
			}
		})
	}
}

func TestGenerateToken(t *testing.T) {
	userID := "test-user-id"
	role := "user"

	token, err := GenerateToken(userID, role)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	if token == "" {
		t.Error("Expected non-empty token")
	}
}

func TestParseToken(t *testing.T) {
	userID := "test-user-id"
	role := "user"

	token, err := GenerateToken(userID, role)
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}

	claims, err := ParseToken(token)
	if err != nil {
		t.Fatalf("ParseToken() error = %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("Expected UserID %s, got %s", userID, claims.UserID)
	}

	if claims.Role != role {
		t.Errorf("Expected role %s, got %s", role, claims.Role)
	}
}

func TestParseInvalidToken(t *testing.T) {
	_, err := ParseToken("invalid.token.here")
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}

func TestGenerateUUID(t *testing.T) {
	uuid1 := GenerateUUID()
	uuid2 := GenerateUUID()

	if uuid1 == "" || uuid2 == "" {
		t.Error("Generated UUIDs should not be empty")
	}

	if uuid1 == uuid2 {
		t.Error("Generated UUIDs should be unique")
	}

	// Basic UUID format check
	if len(uuid1) != 36 {
		t.Errorf("Expected UUID length 36, got %d", len(uuid1))
	}
}
