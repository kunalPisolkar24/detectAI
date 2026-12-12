import { env } from "@/lib/config/env"
import { createConnectClient } from "@/lib/connect/client"
import { ConnectError } from "@/lib/connect/errors"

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
type UsageResponse = {
  dailyCount?: number | string
  totalCount?: number | string
  remaining?: number | string
  dailyLimit?: number | string
  premium?: boolean
}

function toCount(value: number | string | undefined): number {
  const count = Number(value ?? 0)
  return Number.isFinite(count) ? count : 0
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

function clientHeaders(info?: ClientInfo): Record<string, string> {
  const headers: Record<string, string> = {}
  if (info?.ipAddress) headers["X-Client-IP"] = info.ipAddress
  if (info?.userAgent) headers["X-Client-User-Agent"] = info.userAgent
  return headers
}

export class UsersServiceError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly oauthError?: string,
  ) {
    super(message)
    this.name = "UsersServiceError"
  }
}

const AUTH_PROCEDURES = "/users.v1.AuthService"
const USER_PROCEDURES = "/users.v1.UserService"

const client = createConnectClient({
  baseUrl: env.users.url,
  headers: { "x-api-key": env.users.apiKey },
})

async function call<T>(
  procedure: string,
  body: object,
  headers: Record<string, string> = {},
): Promise<T> {
  try {
    return await client.call<T>(procedure, body, headers)
  } catch (error) {
    if (error instanceof ConnectError) {
      throw new UsersServiceError(error.code, error.message, error.oauthError)
    }
    throw error
  }
}

export function register(
  input: {
    email: string
    password: string
    firstName: string
    lastName: string
  },
  clientInfo?: ClientInfo,
): Promise<AuthSession> {
  return call<AuthSession>(
    `${AUTH_PROCEDURES}/Register`,
    {
      email: input.email,
      password: input.password,
      firstName: input.firstName,
      lastName: input.lastName,
    },
    clientHeaders(clientInfo),
  )
}

export function login(
  input: { email: string; password: string },
  clientInfo?: ClientInfo,
): Promise<AuthSession> {
  return call<AuthSession>(
    `${AUTH_PROCEDURES}/Login`,
    {
      email: input.email,
      password: input.password,
    },
    clientHeaders(clientInfo),
  )
}

export type OAuthSignInInput =
  | { provider: "google"; idToken: string }
  | { provider: "github"; accessToken: string }

function oauthBody(input: OAuthSignInInput): object {
  return input.provider === "google"
    ? { provider: "OAUTH_PROVIDER_GOOGLE", idToken: input.idToken }
    : { provider: "OAUTH_PROVIDER_GITHUB", accessToken: input.accessToken }
}

export function oauthSignIn(input: OAuthSignInInput, clientInfo?: ClientInfo): Promise<AuthSession> {
  return call<AuthSession>(`${AUTH_PROCEDURES}/OAuthSignIn`, oauthBody(input), clientHeaders(clientInfo))
}

export type OAuthProvider = OAuthSignInInput["provider"]

export type LinkedAccount = {
  provider: OAuthProvider
  providerEmail: string
  connectedAt: string | null
}

type LinkedAccountResponse = {
  provider?: string
  providerEmail?: string
  connectedAt?: string
}

type ListLinkedAccountsResponse = {
  accounts?: LinkedAccountResponse[]
}

function toLinkedAccount(account: LinkedAccountResponse): LinkedAccount | null {
  const provider =
    account.provider === "OAUTH_PROVIDER_GOOGLE"
      ? "google"
      : account.provider === "OAUTH_PROVIDER_GITHUB"
        ? "github"
        : null
  if (!provider) return null
  return {
    provider,
    providerEmail: account.providerEmail ?? "",
    connectedAt: account.connectedAt ?? null,
  }
}

function toLinkedAccounts(response: ListLinkedAccountsResponse): LinkedAccount[] {
  return (response.accounts ?? [])
    .map(toLinkedAccount)
    .filter((account): account is LinkedAccount => account !== null)
}

export async function linkOAuthAccount(
  sessionId: string,
  input: OAuthSignInInput,
): Promise<LinkedAccount[]> {
  const response = await call<ListLinkedAccountsResponse>(
    `${USER_PROCEDURES}/LinkOAuthAccount`,
    oauthBody(input),
    { "X-Session-Id": sessionId },
  )
  return toLinkedAccounts(response)
}

export async function listLinkedAccounts(sessionId: string): Promise<LinkedAccount[]> {
  const response = await call<ListLinkedAccountsResponse>(
    `${USER_PROCEDURES}/ListLinkedAccounts`,
    {},
    { "X-Session-Id": sessionId },
  )
  return toLinkedAccounts(response)
}

export function getMe(sessionId: string): Promise<UsersServiceUser> {
  return call<UsersServiceUser>(`${USER_PROCEDURES}/GetMe`, {}, {
    "X-Session-Id": sessionId,
  })
}

export async function getUsage(sessionId: string): Promise<Usage> {
  const usage = await call<UsageResponse>(`${USER_PROCEDURES}/GetUsage`, {}, {
    "X-Session-Id": sessionId,
  })

  return {
    dailyCount: toCount(usage.dailyCount),
    totalCount: toCount(usage.totalCount),
    remaining: toCount(usage.remaining),
    dailyLimit: toCount(usage.dailyLimit),
    premium: usage.premium ?? false,
  }
}

export function listSessions(
  sessionId: string,
): Promise<{ sessions: SessionSummary[] }> {
  return call<{ sessions: SessionSummary[] }>(
    `${USER_PROCEDURES}/ListSessions`,
    {},
    { "X-Session-Id": sessionId },
  )
}

export function updateProfile(
  sessionId: string,
  input: { firstName: string; lastName: string },
): Promise<UsersServiceUser> {
  return call<UsersServiceUser>(
    `${USER_PROCEDURES}/UpdateProfile`,
    { firstName: input.firstName, lastName: input.lastName },
    { "X-Session-Id": sessionId },
  )
}

export function revokeSession(
  sessionId: string,
  targetSessionId: string,
): Promise<void> {
  return call<object>(
    `${USER_PROCEDURES}/RevokeSession`,
    { sessionId: targetSessionId },
    { "X-Session-Id": sessionId },
  ).then(() => undefined)
}

export async function logout(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/Logout`, {}, { "X-Session-Id": sessionId })
}

export async function logoutAll(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/LogoutAll`, {}, { "X-Session-Id": sessionId })
}
