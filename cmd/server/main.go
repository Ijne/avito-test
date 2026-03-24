package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/Ijne/avito-test/docs"
	"github.com/Ijne/avito-test/internal/handlers"
	"github.com/Ijne/avito-test/internal/middlewares"
	"github.com/Ijne/avito-test/internal/storage"
)

func main() {
	time.Sleep(3 * time.Second)

	if err := godotenv.Load(); err != nil {
		log.Println("Note: .env file not found, using environment variables")
	}

	PORT := os.Getenv("PORT")
	if PORT == "" {
		PORT = "8080"
	}

	storage.GetDB()
	defer storage.Close()

	if err := storage.ExecuteMigrations(context.Background()); err != nil {
		log.Fatalf("Error executing migrations: %v", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/swagger/*", httpSwagger.WrapHandler)

	r.Post("/dummyLogin", handlers.DummyLoginHandler)
	r.Post("/register", handlers.RegisterHandler)
	r.Post("/login", handlers.LoginHandler)
	r.HandleFunc("/_info", handlers.InfoHandler)

	r.Route("/rooms", func(r chi.Router) {
		r.Use(middlewares.AuthMiddleware)
		r.Get("/list", handlers.ListRoomsHandler)
		r.Post("/create", handlers.CreateRoomHandler)
		r.Post("/{roomId}/schedule/create", handlers.CreateScheduleHandler)
		r.Get("/{roomId}/slots/list", handlers.ListSlotsHandler)
	})

	r.Route("/bookings", func(r chi.Router) {
		r.Use(middlewares.AuthMiddleware)
		r.Post("/create", handlers.CreateBookingHandler)
		r.Get("/list", handlers.ListBookingsHandler)
		r.Get("/my", handlers.ListUserBookingsHandler)
		r.Post("/{bookingId}/cancel", handlers.CancelBookingHandler)
	})

	log.Printf("Starting server on port %s\n", PORT)
	if err := http.ListenAndServe(fmt.Sprintf("0.0.0.0:%s", PORT), r); err != nil {
		log.Fatalf("Error starting server: %v", err)
	}
}
