package limiter

import "context"

type Limiter interface {
	Consume(ctx context.Context, ownerID, scope string, limit int) (Decision, error)
}
