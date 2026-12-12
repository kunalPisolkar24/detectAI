export type UsersServiceUser = {
  id: string
  email: string
  name?: string
  firstName?: string
  lastName?: string
  image?: string
  emailVerified?: boolean
  createdAt?: string
}

export type AuthSession = {
  sessionId: string
  user: UsersServiceUser
}

export type Usage = {
  dailyCount: number
  totalCount: number
  remaining: number
  dailyLimit: number
  premium: boolean
}

// proto3 JSON omits zero-valued scalars, and int64 fields arrive as strings,
// so the wire shape has absent or string counts where Usage has numbers.
export type UsageResponse = {
  dailyCount?: number | string
  totalCount?: number | string
  remaining?: number | string
  dailyLimit?: number | string
  premium?: boolean
}

export type SessionSummary = {
  id: string
  createdAt?: string
  lastSeenAt?: string
  expiresAt?: string
  ipAddress?: string
  browser?: string
  browserVersion?: string
  os?: string
  deviceType?: string
  countryCode?: string
  city?: string
  current?: boolean
}

// End-user metadata forwarded to the users service so sessions are recorded
// against the real client, not this BFF. The users service reads these as
// X-Client-IP / X-Client-User-Agent.
export type ClientInfo = {
  ipAddress?: string
  userAgent?: string
}

export type OAuthSignInInput =
  | { provider: "google"; idToken: string }
  | { provider: "github"; accessToken: string }

export type OAuthProvider = OAuthSignInInput["provider"]

export type LinkedAccount = {
  provider: OAuthProvider
  providerEmail: string
  connectedAt: string | null
}

export type LinkedAccountResponse = {
  provider?: string
  providerEmail?: string
  connectedAt?: string
}

export type ListLinkedAccountsResponse = {
  accounts?: LinkedAccountResponse[]
}
