package models

type OAuthProfile struct {
	Provider          Provider
	ProviderAccountID string
	Email             string
	EmailVerified     bool
	FirstName         string
	LastName          string
	Name              string
	Image             string
}

func (p Provider) IsOAuth() bool {
	return p == ProviderGoogle || p == ProviderGitHub
}
