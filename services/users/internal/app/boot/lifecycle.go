package boot

import (
	"context"
	"log"
)

type closer struct {
	name  string
	close func(context.Context) error
}

type lifecycle struct {
	closers []closer
}

func newLifecycle() *lifecycle {
	return &lifecycle{}
}

func (l *lifecycle) add(name string, close func(context.Context) error) {
	l.closers = append(l.closers, closer{name: name, close: close})
}

func (l *lifecycle) drain() {
	ctx, cancel := context.WithTimeout(context.Background(), disconnectBudget)
	defer cancel()
	for i := len(l.closers) - 1; i >= 0; i-- {
		if err := l.closers[i].close(ctx); err != nil {
			log.Printf("%s disconnect: %v", l.closers[i].name, err)
		}
	}
}
