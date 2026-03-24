package storage

import (
	"context"
	"sync"
	"testing"
	"time"
)

var (
	storageTestInitOnce sync.Once
	storageTestDBReady  bool
)

func requireTestDB(t *testing.T) {
	t.Helper()

	storageTestInitOnce.Do(func() {
		pool := GetDB()
		if pool == nil {
			storageTestDBReady = false
			return
		}

		if err := ExecuteMigrations(context.Background()); err != nil {
			storageTestDBReady = false
			return
		}

		storageTestDBReady = true
	})

	if !storageTestDBReady {
		t.Skip("storage tests skipped: database is not available")
	}
}

func TestCreateAndGetRoom(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()
	roomID := "test-room-id"
	name := "Test Room"
	description := "A test room"
	var capacity *int = nil

	err := CreateRoom(ctx, roomID, name, &description, capacity)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	room, err := GetRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("Failed to get room: %v", err)
	}

	if room == nil {
		t.Fatal("Room not found")
	}

	if room["name"] != name {
		t.Errorf("Expected room name %s, got %s", name, room["name"])
	}
}

func TestListRooms(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()

	rooms, err := ListRooms(ctx)
	if err != nil {
		t.Fatalf("Failed to list rooms: %v", err)
	}

	if rooms == nil {
		t.Fatal("ListRooms returned nil when it should return a slice")
	}
}

func TestScheduleExists(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()
	roomID := "non-existent-room"

	exists, err := ScheduleExists(ctx, roomID)
	if err != nil {
		t.Fatalf("Failed to check schedule existence: %v", err)
	}

	if exists {
		t.Error("Schedule should not exist for non-existent room")
	}
}

func TestSlotIsBooked(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()
	slotID := "non-existent-slot"

	booked, err := SlotIsBooked(ctx, slotID)
	if err != nil {
		t.Fatalf("Failed to check slot booking: %v", err)
	}

	if booked {
		t.Error("Slot should not be booked")
	}
}

func TestListAvailableSlots(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()
	roomID := "test-room-id"
	date := time.Now().UTC()

	slots, err := ListAvailableSlots(ctx, roomID, date)
	if err != nil {
		t.Fatalf("Failed to list available slots: %v", err)
	}

	if slots == nil {
		t.Fatal("ListAvailableSlots returned nil when it should return a slice")
	}
}

func TestListBookings(t *testing.T) {
	requireTestDB(t)

	ctx := context.Background()

	bookings, total, err := ListBookings(ctx, 1, 20)
	if err != nil {
		t.Fatalf("Failed to list bookings: %v", err)
	}

	if bookings == nil {
		t.Fatal("ListBookings returned nil when it should return a slice")
	}

	if total < 0 {
		t.Errorf("Expected non-negative total, got %d", total)
	}
}
