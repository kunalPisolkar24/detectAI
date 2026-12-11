import { env } from "@/lib/config/env"
import { ConnectError, createConnectClient } from "@/lib/connect/client"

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

export type AccessToken = {
  accessToken: string
  expiresIn: number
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

export function oauthSignIn(input: OAuthSignInInput, clientInfo?: ClientInfo): Promise<AuthSession> {
  const body =
    input.provider === "google"
      ? { provider: "OAUTH_PROVIDER_GOOGLE", idToken: input.idToken }
      : { provider: "OAUTH_PROVIDER_GITHUB", accessToken: input.accessToken }
  return call<AuthSession>(`${AUTH_PROCEDURES}/OAuthSignIn`, body, clientHeaders(clientInfo))
}

// Refresh slides the users-service session expiry forward. The session id
// does not change, so callers can keep using it unchanged.
export function refresh(sessionId: string): Promise<AccessToken> {
  return call<AccessToken>(`${AUTH_PROCEDURES}/Refresh`, {}, { "X-Session-Id": sessionId })
}

export function getMe(sessionId: string): Promise<UsersServiceUser> {
  return call<UsersServiceUser>(`${USER_PROCEDURES}/GetMe`, {}, {
    "X-Session-Id": sessionId,
  })
}

export async function logout(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/Logout`, {}, { "X-Session-Id": sessionId })
}

export async function logoutAll(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/LogoutAll`, {}, { "X-Session-Id": sessionId })
}
