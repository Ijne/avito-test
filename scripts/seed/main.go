package main

import (
	"context"
	"log"
	"time"

	"github.com/Ijne/avito-test/internal/storage"
	"github.com/Ijne/avito-test/internal/tools"
)

func main() {
	if storage.GetDB() == nil {
		log.Println("Database is unavailable, aborting seed")
		return
	}
	defer storage.Close()

	ctx := context.Background()
	log.Println("Starting database seeding...")

	rooms := []struct {
		name        string
		description string
		capacity    int
	}{
		{"Meeting Room A", "Spacious meeting room", 20},
		{"Meeting Room B", "Small team room", 8},
		{"Conference Room", "Large conference hall", 50},
		{"Board Room", "Executive board room", 12},
		{"Focus Room", "Quiet focus area", 2},
	}

	roomIDs := make([]string, 0)

	for _, room := range rooms {
		roomID := tools.GenerateUUID()
		if err := storage.CreateRoom(ctx, roomID, room.name, &room.description, &room.capacity); err != nil {
			log.Printf("Error creating room %s: %v", room.name, err)
			continue
		}
		roomIDs = append(roomIDs, roomID)
		log.Printf("Created room: %s (%s)", room.name, roomID)
	}

	for i, roomID := range roomIDs {
		scheduleID := tools.GenerateUUID()
		daysOfWeek := []int{1, 2, 3, 4, 5}
		startTime := "09:00"
		endTime := "18:00"

		if err := storage.CreateSchedule(ctx, scheduleID, roomID, daysOfWeek, startTime, endTime); err != nil {
			log.Printf("Error creating schedule for room %d: %v", i, err)
			continue
		}

		log.Printf("Created schedule for room %d (Mon-Fri 09:00-18:00)", i)

		generateSlotsForRoom(roomID, daysOfWeek, startTime, endTime)
	}

	if len(roomIDs) == 0 {
		log.Println("No rooms were created, skipping test booking creation")
		log.Println("Database seeding completed with warnings")
		return
	}

	now := time.Now().UTC()

	tomorrow := now.AddDate(0, 0, 1)
	slots, err := storage.ListAvailableSlots(ctx, roomIDs[0], tomorrow)
	if err != nil {
		log.Printf("Error listing slots: %v", err)
	} else if len(slots) > 0 {
		firstSlot := slots[0]
		bookingID := tools.GenerateUUID()
		if err := storage.CreateBooking(ctx, bookingID, firstSlot["id"].(string), tools.UserUserID, nil); err != nil {
			log.Printf("Error creating booking: %v", err)
		} else {
			log.Printf("Created test booking: %s", bookingID)
		}
	}

	log.Println("Database seeding completed!")
}

func generateSlotsForRoom(roomID string, daysOfWeek []int, startTimeStr, endTimeStr string) {
	ctx := context.Background()

	startHour := 9
	startMin := 0
	endHour := 18
	endMin := 0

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
			}

			currentTime = slotEnd
		}
	}
}
