package boot

import (
	"context"
	"log"
	"time"
)

type closer struct {
	name   string
	budget time.Duration
	close  func(context.Context) error
}

// Lifecycle is a registry of named closers drained in registration order.
type Lifecycle struct {
	closers []closer
}

func NewLifecycle() *Lifecycle {
	return &Lifecycle{}
}

func (l *Lifecycle) Add(name string, budget time.Duration, close func(context.Context) error) {
	l.closers = append(l.closers, closer{name: name, budget: budget, close: close})
}

func (l *Lifecycle) Drain() {
	for _, c := range l.closers {
		ctx, cancel := context.WithTimeout(context.Background(), c.budget)
		if err := c.close(ctx); err != nil {
			log.Printf("%s: %v", c.name, err)
		}
		cancel()
	}
}
