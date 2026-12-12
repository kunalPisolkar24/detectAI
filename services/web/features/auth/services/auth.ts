import { CredentialsSignin } from "next-auth"

import { verifyTurnstileAction } from "@/features/auth/actions/verify-turnstile"
import {
  LoginSchema,
  SignupSchema,
  type LoginValues,
  type SignupValues,
} from "@/features/auth/schemas/auth"
import {
  getMe,
  linkOAuthAccount as linkOAuthAccountRpc,
  login,
  oauthSignIn,
  register,
  UsersServiceError,
  type ClientInfo,
  type LinkedAccount,
  type OAuthSignInInput,
} from "@/lib/users/client"

export type { ClientInfo }

export type AuthCredentials = {
  email?: unknown
  password?: unknown
  confirmPassword?: unknown
  firstName?: unknown
  lastName?: unknown
  intent?: unknown
  turnstileToken?: unknown
}

export type AuthenticatedUser = {
  id: string
  email: string
  name: string
  image?: string | null
  sessionId: string
}

function fail(code: string): never {
  const error = new CredentialsSignin()
  error.message = `authentication failed: ${code}`
  // Expected failures are already shown in the UI; Auth.js otherwise dumps the stack.
  delete error.stack
  throw Object.assign(error, { code })
}

function serviceFailure(error: unknown, registration: boolean): never {
  if (error instanceof UsersServiceError) {
    if (registration && error.code === "already_exists") fail("email_taken")
    if (!registration && (error.code === "unauthenticated" || error.code === "invalid_argument")) {
      fail("invalid_credentials")
    }
  }
  console.error("users service authentication failed", error)
  fail("service_unavailable")
}

function oauthServiceFailure(error: unknown): never {
  if (error instanceof UsersServiceError) {
    switch (error.oauthError ?? error.code) {
      case "verification_failed":
      case "unauthenticated":
        fail("verification_failed")
      case "email_mismatch":
        fail("email_mismatch")
      case "email_unverified":
      case "failed_precondition":
        fail("email_unverified")
      case "provider_linked":
      case "already_exists":
        fail("provider_linked")
    }
  }
  console.error("oauth authentication failed", error)
  fail("service_unavailable")
}

function asText(value: unknown): string {
  return typeof value === "string" ? value : ""
}

function parseCredentials(credentials: AuthCredentials, registration: boolean): SignupValues | LoginValues {
  if (registration) {
    const parsed = SignupSchema.safeParse({
      email: credentials.email,
      password: credentials.password,
      confirmPassword: credentials.confirmPassword,
      firstName: credentials.firstName,
      lastName: credentials.lastName,
    })
    if (!parsed.success) fail("invalid_credentials")
    return parsed.data
  }

  const parsed = LoginSchema.safeParse({
    email: credentials.email,
    password: credentials.password,
  })
  if (!parsed.success) fail("invalid_credentials")
  return parsed.data
}

async function exchange(
  values: SignupValues | LoginValues,
  registration: boolean,
  turnstileToken: string,
  clientInfo?: ClientInfo,
): Promise<AuthenticatedUser> {
  const { verified } = await verifyTurnstileAction(turnstileToken)
  if (!verified) fail("captcha_failed")

  const email = values.email.trim().toLowerCase()

  const session =
    registration && "firstName" in values && "lastName" in values
      ? await register(
          {
            email,
            password: values.password,
            firstName: values.firstName,
            lastName: values.lastName,
          },
          clientInfo,
        ).catch((error: unknown) => serviceFailure(error, true))
      : await login({ email, password: values.password }, clientInfo).catch((error: unknown) =>
          serviceFailure(error, false),
        )

  const user = session.user
  const name =
    user.name?.trim() ||
    [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
    email

  return {
    id: user.id,
    email: user.email,
    name,
    image: user.image ?? null,
    sessionId: session.sessionId,
  }
}

export async function authenticate(
  credentials: AuthCredentials,
  clientInfo?: ClientInfo,
): Promise<AuthenticatedUser> {
  const registration = credentials.intent === "signup"
  const values = parseCredentials(credentials, registration)
  return exchange(values, registration, asText(credentials.turnstileToken), clientInfo)
}

// Validates the users-service session via GetMe, which also slides its
// expiry forward server-side on activity. Throws UsersServiceError
// (code "unauthenticated") when the session is expired or revoked.
export async function validateUsersSession(sessionId: string): Promise<void> {
  await getMe(sessionId)
}

function headerValue(headers: unknown, name: string): string | undefined {
  if (!headers || typeof headers !== "object") return undefined
  const getter = (headers as { get?: unknown }).get
  if (typeof getter === "function") {
    const value = (getter as (key: string) => string | null).call(headers, name)
    return value ?? undefined
  }
  const record = headers as Record<string, string | string[] | undefined>
  const value = record[name] ?? record[name.toLowerCase()]
  return Array.isArray(value) ? value[0] : value
}

// Extracts end-user IP/UA from an Auth.js callback request, mirroring the
// precedence the users service applies to forwarded headers.
export function clientInfoFromRequest(request: unknown): ClientInfo | undefined {
  if (!request || typeof request !== "object") return undefined
  const headers = (request as { headers?: unknown }).headers
  const forwardedFor = headerValue(headers, "x-forwarded-for")
  const ipAddress =
    headerValue(headers, "x-client-ip") ??
    forwardedFor?.split(",")[0]?.trim() ??
    headerValue(headers, "x-real-ip")
  const userAgent = headerValue(headers, "user-agent")
  if (!ipAddress && !userAgent) return undefined
  return { ipAddress, userAgent }
}

export type OAuthAccount = {
  provider?: string | null
  id_token?: string | null
  access_token?: string | null
}

function oauthInputFromAccount(account: OAuthAccount): OAuthSignInInput | null {
  return account.provider === "google" && account.id_token
    ? { provider: "google", idToken: account.id_token }
    : account.provider === "github" && account.access_token
      ? { provider: "github", accessToken: account.access_token }
      : null
}

export type LinkOAuthErrorKey =
  | "verification_failed"
  | "email_unverified"
  | "email_mismatch"
  | "provider_linked"
  | "invalid_argument"
  | "session_expired"
  | "service_unavailable"

export type LinkOAuthResult =
  | { ok: true; accounts: LinkedAccount[] }
  | { ok: false; key: LinkOAuthErrorKey }

function linkErrorKey(error: unknown): LinkOAuthErrorKey {
  if (error instanceof UsersServiceError) {
    switch (error.oauthError ?? error.code) {
      case "verification_failed":
        return "verification_failed"
      case "email_mismatch":
        return "email_mismatch"
      case "email_unverified":
      case "failed_precondition":
        return "email_unverified"
      case "provider_linked":
      case "already_exists":
        return "provider_linked"
      case "invalid_argument":
        return "invalid_argument"
      case "unauthenticated":
        return "session_expired"
    }
  }
  console.error("oauth account linking failed", error)
  return "service_unavailable"
}

// Links the provider account to the already signed-in users session. Unlike
// authenticateOAuth this never creates a new users session.
export async function linkOAuthAccount(
  account: OAuthAccount,
  sessionId: string,
): Promise<LinkOAuthResult> {
  const input = oauthInputFromAccount(account)
  if (!input) return { ok: false, key: "verification_failed" }

  try {
    const accounts = await linkOAuthAccountRpc(sessionId, input)
    return { ok: true, accounts }
  } catch (error) {
    return { ok: false, key: linkErrorKey(error) }
  }
}

export async function authenticateOAuth(
  account: OAuthAccount,
  clientInfo?: ClientInfo,
): Promise<AuthenticatedUser> {
  const input = oauthInputFromAccount(account)
  if (!input) fail("verification_failed")

  const session = await oauthSignIn(input, clientInfo).catch(oauthServiceFailure)
  const user = session.user
  const name =
    user.name?.trim() ||
    [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
    user.email

  return {
    id: user.id,
    email: user.email,
    name,
    image: user.image ?? null,
    sessionId: session.sessionId,
  }
}
