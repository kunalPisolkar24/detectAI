package cache

func NewCachedUsers(deps CachedUsersDependencies) *CachedUsers {
	return &CachedUsers{
		repo:         deps.Repo,
		store:        deps.Store,
		locker:       deps.Locker,
		policy:       deps.Policy,
		queryTimeout: deps.QueryTimeout,
		flights:      deps.Flights,
		telemetry:    deps.Telemetry,
	}
}

func NewCachedSessions(deps CachedSessionsDependencies) *CachedSessions {
	return &CachedSessions{
		repo:         deps.Repo,
		store:        deps.Store,
		locker:       deps.Locker,
		policy:       deps.Policy,
		queryTimeout: deps.QueryTimeout,
		flights:      deps.Flights,
		telemetry:    deps.Telemetry,
	}
}
