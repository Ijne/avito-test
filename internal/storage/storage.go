package storage

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var ErrSlotAlreadyBooked = errors.New("slot already booked")

var (
	dbPool *pgxpool.Pool
	once   sync.Once
)

func GetDB() *pgxpool.Pool {
	once.Do(initDB)
	return dbPool
}

func initDB() {
	if err := godotenv.Load(".env", "../.env", "../../.env", "../../../.env"); err != nil {
		log.Println("Note: .env file not found, using env variables")
	}

	DB_HOST := os.Getenv("DB_HOST")
	DB_PORT := os.Getenv("DB_PORT")
	DB_USER := os.Getenv("DB_USER")
	DB_PASSWORD := os.Getenv("DB_PASSWORD")
	DB_NAME := os.Getenv("DB_NAME")
	DB_SSLMODE := os.Getenv("DB_SSLMODE")

	connStr := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		DB_USER, DB_PASSWORD, DB_HOST, DB_PORT, DB_NAME, DB_SSLMODE)

	config, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		log.Printf("Error parsing database config: %s", err)
		return
	}

	config.MaxConns = 25
	config.MinConns = 5
	config.MaxConnIdleTime = 30 * time.Minute
	config.MaxConnLifetime = 1 * time.Hour

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		log.Printf("Error creating database pool: %s", err)
		return
	}

	if err := pool.Ping(context.Background()); err != nil {
		log.Printf("Error pinging database: %s", err)
		return
	}

	dbPool = pool
	log.Println("Database connection established")
}

func Close() {
	if dbPool != nil {
		dbPool.Close()
	}
}

func ExecuteMigrations(ctx context.Context) error {
	if dbPool == nil {
		return fmt.Errorf("database is not initialized")
	}

	migrations := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY,
			email VARCHAR(255) UNIQUE NOT NULL,
			password VARCHAR(255) NOT NULL,
			role VARCHAR(50) NOT NULL DEFAULT 'user',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rooms (
			id UUID PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			description TEXT,
			capacity INTEGER,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS schedules (
			id UUID PRIMARY KEY,
			room_id UUID NOT NULL UNIQUE,
			days_of_week INTEGER[] NOT NULL,
			start_time VARCHAR(5) NOT NULL,
			end_time VARCHAR(5) NOT NULL,
			FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE
		)`,

		`CREATE TABLE IF NOT EXISTS slots (
			id UUID PRIMARY KEY,
			room_id UUID NOT NULL,
			start_time TIMESTAMP NOT NULL,
			end_time TIMESTAMP NOT NULL,
			FOREIGN KEY (room_id) REFERENCES rooms(id) ON DELETE CASCADE,
			UNIQUE(room_id, start_time, end_time)
		)`,

		`CREATE TABLE IF NOT EXISTS bookings (
			id UUID PRIMARY KEY,
			slot_id UUID NOT NULL,
			user_id UUID NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'active',
			conference_link VARCHAR(255),
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (slot_id) REFERENCES slots(id) ON DELETE CASCADE,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`ALTER TABLE bookings DROP CONSTRAINT IF EXISTS bookings_slot_id_key`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_bookings_active_slot_unique ON bookings(slot_id) WHERE status = 'active'`,

		`CREATE INDEX IF NOT EXISTS idx_slots_room_start ON slots(room_id, start_time)`,
		`CREATE INDEX IF NOT EXISTS idx_bookings_user_status ON bookings(user_id, status)`,
		`CREATE INDEX IF NOT EXISTS idx_bookings_slot_status ON bookings(slot_id, status)`,
	}

	for _, migration := range migrations {
		if _, err := dbPool.Exec(ctx, migration); err != nil {
			return fmt.Errorf("error executing migration: %w", err)
		}
	}

	log.Println("Migrations executed successfully")
	return nil
}

func UserExists(ctx context.Context, userID string) (bool, error) {
	var exists bool
	err := dbPool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)", userID).Scan(&exists)
	return exists, err
}

func CreateUser(ctx context.Context, userID, email, passwordHash, role string) error {
	_, err := dbPool.Exec(ctx,
		"INSERT INTO users (id, email, password, role, created_at) VALUES ($1, $2, $3, $4, $5)",
		userID, email, passwordHash, role, time.Now().UTC())
	return err
}

func GetUserByEmail(ctx context.Context, email string) (map[string]interface{}, error) {
	var userID, password, role string
	var createdAt time.Time

	err := dbPool.QueryRow(ctx,
		"SELECT id, password, role, created_at FROM users WHERE email = $1",
		email).Scan(&userID, &password, &role, &createdAt)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return map[string]interface{}{
		"id":        userID,
		"email":     email,
		"password":  password,
		"role":      role,
		"createdAt": createdAt,
	}, nil
}

func CreateRoom(ctx context.Context, roomID, name string, description *string, capacity *int) error {
	_, err := dbPool.Exec(ctx,
		"INSERT INTO rooms (id, name, description, capacity, created_at) VALUES ($1, $2, $3, $4, $5)",
		roomID, name, description, capacity, time.Now().UTC())
	return err
}

func GetRoom(ctx context.Context, roomID string) (map[string]interface{}, error) {
	var name string
	var description *string
	var capacity *int
	var createdAt time.Time

	err := dbPool.QueryRow(ctx,
		"SELECT name, description, capacity, created_at FROM rooms WHERE id = $1",
		roomID).Scan(&name, &description, &capacity, &createdAt)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return map[string]interface{}{
		"id":          roomID,
		"name":        name,
		"description": description,
		"capacity":    capacity,
		"createdAt":   createdAt,
	}, nil
}

func ListRooms(ctx context.Context) ([]map[string]interface{}, error) {
	rows, err := dbPool.Query(ctx,
		"SELECT id, name, description, capacity, created_at FROM rooms ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rooms []map[string]interface{}
	for rows.Next() {
		var id, name string
		var description *string
		var capacity *int
		var createdAt time.Time

		if err := rows.Scan(&id, &name, &description, &capacity, &createdAt); err != nil {
			return nil, err
		}

		rooms = append(rooms, map[string]interface{}{
			"id":          id,
			"name":        name,
			"description": description,
			"capacity":    capacity,
			"createdAt":   createdAt,
		})
	}

	return rooms, rows.Err()
}

func ScheduleExists(ctx context.Context, roomID string) (bool, error) {
	var exists bool
	err := dbPool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schedules WHERE room_id = $1)", roomID).Scan(&exists)
	return exists, err
}

func CreateSchedule(ctx context.Context, scheduleID, roomID string, daysOfWeek []int, startTime, endTime string) error {
	_, err := dbPool.Exec(ctx,
		"INSERT INTO schedules (id, room_id, days_of_week, start_time, end_time) VALUES ($1, $2, $3, $4, $5)",
		scheduleID, roomID, daysOfWeek, startTime, endTime)
	return err
}

func GetScheduleByRoom(ctx context.Context, roomID string) (map[string]interface{}, error) {
	var scheduleID string
	var daysOfWeek []int
	var startTime, endTime string

	err := dbPool.QueryRow(ctx,
		"SELECT id, days_of_week, start_time, end_time FROM schedules WHERE room_id = $1",
		roomID).Scan(&scheduleID, &daysOfWeek, &startTime, &endTime)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return map[string]interface{}{
		"id":         scheduleID,
		"roomId":     roomID,
		"daysOfWeek": daysOfWeek,
		"startTime":  startTime,
		"endTime":    endTime,
	}, nil
}

func CreateSlot(ctx context.Context, slotID, roomID string, startTime, endTime time.Time) error {
	_, err := dbPool.Exec(ctx,
		"INSERT INTO slots (id, room_id, start_time, end_time) VALUES ($1, $2, $3, $4)",
		slotID, roomID, startTime, endTime)
	return err
}

func SlotExists(ctx context.Context, slotID string) (bool, error) {
	var exists bool
	err := dbPool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM slots WHERE id = $1)", slotID).Scan(&exists)
	return exists, err
}

func GetSlot(ctx context.Context, slotID string) (map[string]interface{}, error) {
	var roomID string
	var startTime, endTime time.Time

	err := dbPool.QueryRow(ctx,
		"SELECT room_id, start_time, end_time FROM slots WHERE id = $1",
		slotID).Scan(&roomID, &startTime, &endTime)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return map[string]interface{}{
		"id":     slotID,
		"roomId": roomID,
		"start":  startTime,
		"end":    endTime,
	}, nil
}

func ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]map[string]interface{}, error) {
	startOfDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := startOfDay.Add(24 * time.Hour)

	rows, err := dbPool.Query(ctx,
		`SELECT s.id, s.room_id, s.start_time, s.end_time 
		 FROM slots s
		 LEFT JOIN bookings b ON s.id = b.slot_id AND b.status = 'active'
		 WHERE s.room_id = $1 
		 AND s.start_time >= $2 
		 AND s.start_time < $3
		 AND b.id IS NULL
		 ORDER BY s.start_time`,
		roomID, startOfDay, endOfDay)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var slots []map[string]interface{}
	for rows.Next() {
		var id, roomIDResult string
		var startTime, endTime time.Time

		if err := rows.Scan(&id, &roomIDResult, &startTime, &endTime); err != nil {
			return nil, err
		}

		slots = append(slots, map[string]interface{}{
			"id":     id,
			"roomId": roomIDResult,
			"start":  startTime,
			"end":    endTime,
		})
	}

	return slots, rows.Err()
}

func CreateBooking(ctx context.Context, bookingID, slotID, userID string, conferenceLink *string) error {
	_, err := dbPool.Exec(ctx,
		"INSERT INTO bookings (id, slot_id, user_id, status, conference_link, created_at) VALUES ($1, $2, $3, 'active', $4, $5)",
		bookingID, slotID, userID, conferenceLink, time.Now().UTC())
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrSlotAlreadyBooked
		}
	}
	return err
}

func SlotIsBooked(ctx context.Context, slotID string) (bool, error) {
	var booked bool
	err := dbPool.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM bookings WHERE slot_id = $1 AND status = 'active')",
		slotID).Scan(&booked)
	return booked, err
}

func GetBooking(ctx context.Context, bookingID string) (map[string]interface{}, error) {
	var slotID, userID, status string
	var conferenceLink *string
	var createdAt time.Time

	err := dbPool.QueryRow(ctx,
		"SELECT slot_id, user_id, status, conference_link, created_at FROM bookings WHERE id = $1",
		bookingID).Scan(&slotID, &userID, &status, &conferenceLink, &createdAt)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return map[string]interface{}{
		"id":             bookingID,
		"slotId":         slotID,
		"userId":         userID,
		"status":         status,
		"conferenceLink": conferenceLink,
		"createdAt":      createdAt,
	}, nil
}

func CancelBooking(ctx context.Context, bookingID string) error {
	_, err := dbPool.Exec(ctx,
		"UPDATE bookings SET status = 'cancelled' WHERE id = $1",
		bookingID)
	return err
}

func ListBookings(ctx context.Context, page, pageSize int) ([]map[string]interface{}, int, error) {
	var total int
	err := dbPool.QueryRow(ctx, "SELECT COUNT(*) FROM bookings").Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	rows, err := dbPool.Query(ctx,
		`SELECT id, slot_id, user_id, status, conference_link, created_at 
		 FROM bookings 
		 ORDER BY created_at DESC 
		 LIMIT $1 OFFSET $2`,
		pageSize, offset)

	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var bookings []map[string]interface{}
	for rows.Next() {
		var id, slotID, userID, status string
		var conferenceLink *string
		var createdAt time.Time

		if err := rows.Scan(&id, &slotID, &userID, &status, &conferenceLink, &createdAt); err != nil {
			return nil, 0, err
		}

		bookings = append(bookings, map[string]interface{}{
			"id":             id,
			"slotId":         slotID,
			"userId":         userID,
			"status":         status,
			"conferenceLink": conferenceLink,
			"createdAt":      createdAt,
		})
	}

	return bookings, total, rows.Err()
}

func ListUserBookings(ctx context.Context, userID string) ([]map[string]interface{}, error) {
	now := time.Now().UTC()

	rows, err := dbPool.Query(ctx,
		`SELECT b.id, b.slot_id, b.user_id, b.status, b.conference_link, b.created_at
		 FROM bookings b
		 INNER JOIN slots s ON b.slot_id = s.id
		 WHERE b.user_id = $1 AND s.start_time >= $2
		 ORDER BY s.start_time ASC`,
		userID, now)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []map[string]interface{}
	for rows.Next() {
		var id, slotID, userIDResult, status string
		var conferenceLink *string
		var createdAt time.Time

		if err := rows.Scan(&id, &slotID, &userIDResult, &status, &conferenceLink, &createdAt); err != nil {
			return nil, err
		}

		bookings = append(bookings, map[string]interface{}{
			"id":             id,
			"slotId":         slotID,
			"userId":         userIDResult,
			"status":         status,
			"conferenceLink": conferenceLink,
			"createdAt":      createdAt,
		})
	}

	return bookings, rows.Err()
}
