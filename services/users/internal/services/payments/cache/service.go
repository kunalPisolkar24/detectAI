package cache

func NewCachedSubscriptions(deps Dependencies) *CachedSubscriptions {
	return &CachedSubscriptions{
		repo:         deps.Repo,
		store:        deps.Store,
		locker:       deps.Locker,
		policy:       deps.Policy,
		queryTimeout: deps.QueryTimeout,
		flights:      deps.Flights,
		telemetry:    deps.Telemetry,
	}
}
