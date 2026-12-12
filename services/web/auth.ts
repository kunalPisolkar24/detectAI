import NextAuth from "next-auth"
import { getToken } from "next-auth/jwt"
import Credentials from "next-auth/providers/credentials"
import GitHub from "next-auth/providers/github"
import Google from "next-auth/providers/google"

import { clientInfoFromRequest } from "@/features/auth/services/client-info"
import { authenticate } from "@/features/auth/services/credentials"
import { authenticateOAuth, linkOAuthAccount } from "@/features/auth/services/oauth"
import { validateUsersSession } from "@/features/auth/services/session"
import { env, isDev } from "@/lib/config/env"
import { UsersServiceError } from "@/lib/users/client"
import { readLinkIntent } from "@/lib/users/link-intent"

type TokenUser = {
  id?: string
  sessionId?: string
}

const SESSION_CHECK_INTERVAL_SECONDS = 60 * 60

type SessionToken = {
  sessionId?: unknown
  usersCheckedAt?: unknown
  exp?: number
}

// Validates the users-service session at most hourly; GetMe also slides
// its expiry forward server-side. Returns true when the users service
// says the session is expired or revoked, so the caller can invalidate
// the local token. Transient failures keep the session and retry on the
// next window.
async function validateUsersSessionIfDue(token: SessionToken): Promise<boolean> {
  if (typeof token.sessionId !== "string") return false

  const now = Math.floor(Date.now() / 1000)
  const lastCheckedAt = typeof token.usersCheckedAt === "number" ? token.usersCheckedAt : 0
  if (now - lastCheckedAt < SESSION_CHECK_INTERVAL_SECONDS) return false

  token.usersCheckedAt = now
  try {
    await validateUsersSession(token.sessionId)
    return false
  } catch (error) {
    if (error instanceof UsersServiceError && error.code === "unauthenticated") {
      return true
    }
    console.error("users service session validation failed", error)
    return false
  }
}

const credentials = Credentials({
  credentials: {
    email: { label: "Email", type: "email" },
    password: { label: "Password", type: "password" },
    confirmPassword: { label: "Confirm Password", type: "password" },
    firstName: { label: "First Name" },
    lastName: { label: "Last Name" },
    intent: { label: "Intent" },
    turnstileToken: { label: "Turnstile token" },
  },
  authorize: (credentials, request) => authenticate(credentials, clientInfoFromRequest(request)),
})

// The lazy config form gives callbacks the current request. The OAuth
// linking flow needs it: the intent cookie set by the link start endpoint
// and the previous session token both arrive on the provider callback
// request, while the jwt/signIn callback params carry neither.
export const { handlers, auth, signIn, signOut } = NextAuth((request) => ({
  providers: [
    GitHub({ clientId: env.auth.github.id, clientSecret: env.auth.github.secret }),
    Google({ clientId: env.auth.google.id, clientSecret: env.auth.google.secret }),
    credentials,
  ],
  session: { strategy: "jwt" },
  secret: env.auth.secret,
  trustHost: isDev,
  pages: { signIn: "/login", error: "/login" },
  callbacks: {
    async signIn({ account }) {
      if (!account || (account.provider !== "google" && account.provider !== "github")) {
        return true
      }

      const intent = readLinkIntent(request?.headers.get("cookie"))
      if (!intent || intent !== account.provider) return true

      const existing = request ? await getToken({ req: request, secret: env.auth.secret }) : null
      const existingSessionId =
        typeof existing?.sessionId === "string" ? existing.sessionId : null
      if (!existingSessionId) return true

      const result = await linkOAuthAccount(account, existingSessionId)
      return result.ok
        ? `/settings?link=linked&provider=${account.provider}`
        : `/settings?link_error=${result.key}&provider=${account.provider}`
    },
    async jwt(params) {
      const { token, user, account, trigger, session: sessionUpdate } = params
      const requestFromParams = (params as { request?: unknown }).request
      const clientInfo = clientInfoFromRequest(requestFromParams ?? request)
      if (trigger === "update") {
        const name = (sessionUpdate as { name?: unknown } | undefined)?.name
        if (typeof name === "string" && name.trim()) {
          token.name = name
        }
      }
      if (account && (account.provider === "google" || account.provider === "github")) {
        const oauthUser = await authenticateOAuth(account, clientInfo)
        token.sessionId = oauthUser.sessionId
        token.usersCheckedAt = Math.floor(Date.now() / 1000)
        token.sub = oauthUser.id
        token.name = oauthUser.name
        token.email = oauthUser.email
        token.picture = oauthUser.image
        return token
      }

      const credentialUser = user as TokenUser | undefined
      if (credentialUser?.sessionId) {
        token.sessionId = credentialUser.sessionId
        token.usersCheckedAt = Math.floor(Date.now() / 1000)
        return token
      }

      if (await validateUsersSessionIfDue(token)) {
        return null as unknown as typeof token
      }
      return token
    },
    session({ session, token }) {
      if (session.user && token.sub) {
        session.user.id = token.sub
      }
      return session
    },
  },
}))
