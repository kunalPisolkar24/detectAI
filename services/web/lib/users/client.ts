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

export class UsersServiceError extends Error {
  constructor(
    readonly code: string,
    message: string,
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
      throw new UsersServiceError(error.code, error.message)
    }
    throw error
  }
}

export function register(input: {
  email: string
  password: string
  firstName: string
  lastName: string
}): Promise<AuthSession> {
  return call<AuthSession>(`${AUTH_PROCEDURES}/Register`, {
    email: input.email,
    password: input.password,
    firstName: input.firstName,
    lastName: input.lastName,
  })
}

export function login(input: { email: string; password: string }): Promise<AuthSession> {
  return call<AuthSession>(`${AUTH_PROCEDURES}/Login`, {
    email: input.email,
    password: input.password,
  })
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
