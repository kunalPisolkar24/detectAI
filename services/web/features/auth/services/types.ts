import type { AuthSession, LinkedAccount } from "@/lib/users/client"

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

export function toAuthenticatedUser(
  session: AuthSession,
  fallbackEmail: string,
): AuthenticatedUser {
  const user = session.user
  const name =
    user.name?.trim() ||
    [user.firstName, user.lastName].filter(Boolean).join(" ").trim() ||
    fallbackEmail

  return {
    id: user.id,
    email: user.email,
    name,
    image: user.image ?? null,
    sessionId: session.sessionId,
  }
}

export type OAuthAccount = {
  provider?: string | null
  id_token?: string | null
  access_token?: string | null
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
