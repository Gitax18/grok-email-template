package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found")
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)

	r.Post("/generate-email", GenerateEmail)
	r.Get("/get-email", GetEmail)

	fmt.Println("Server running on port 4000...")

	err = http.ListenAndServe(":4000", r)
	if err != nil {
		fmt.Println("Server failed:", err)
	}
}
