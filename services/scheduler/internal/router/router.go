// Package router wires the dev probe surface onto the gin engine.
package router

import (
	"github.com/gin-gonic/gin"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/handlers/probes"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
)

// New builds the dev HTTP engine; scheduled work never enters through it.
func New(obs observability.Telemetry) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	observability.Wire(obs, r)
	r.Use(gin.Logger(), gin.Recovery())

	v1 := r.Group("/api/v1")
	v1.GET("/health", probes.Health)
	v1.GET("/ready", probes.Ready)
	return r
}
