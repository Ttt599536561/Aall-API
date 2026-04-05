package main

import (
	"log"

	"github.com/example/aall-api/server/internal/app"
)

func main() {
	application, err := app.New()
	if err != nil {
		log.Fatalf("bootstrap server: %v", err)
	}

	if err := application.Run(); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
