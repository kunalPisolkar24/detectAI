package main

import (
	"log"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/boot"
)

func main() {
	if err := boot.Run(); err != nil {
		log.Fatal(err)
	}
}
