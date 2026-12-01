package main

import (
	"log"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/boot"
)

func main() {
	if err := boot.Run(); err != nil {
		log.Fatal(err)
	}
}
