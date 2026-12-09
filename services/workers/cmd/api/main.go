package main

import (
	"log"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/app/boot"
)

func main() {
	if err := boot.Run(); err != nil {
		log.Fatal(err)
	}
}
