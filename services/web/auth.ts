import NextAuth from "next-auth"
import Credentials from "next-auth/providers/credentials"
import GitHub from "next-auth/providers/github"
import Google from "next-auth/providers/google"

import { authenticate, authenticateOAuth } from "@/features/auth/services/auth"
import { env, isDev, isPreview } from "@/lib/config/env"

type TokenUser = {
  id?: string
  sessionId?: string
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
    previewAccountId: { label: "Preview Account ID" },
    previewAccountName: { label: "Preview Account Name" },
  },
  authorize: (credentials) => authenticate(credentials),
})

export const { handlers, auth, signIn, signOut } = NextAuth({
  providers: isPreview
    ? [credentials]
    : [
        GitHub({ clientId: env.auth.github.id, clientSecret: env.auth.github.secret }),
        Google({ clientId: env.auth.google.id, clientSecret: env.auth.google.secret }),
        credentials,
      ],
  session: { strategy: "jwt" },
  secret: env.auth.secret,
  trustHost: isDev || isPreview,
  pages: { signIn: "/login", error: "/login" },
  callbacks: {
    async jwt({ token, user, account }) {
      if (account && (account.provider === "google" || account.provider === "github")) {
        const oauthUser = await authenticateOAuth(account)
        token.sessionId = oauthUser.sessionId
        token.sub = oauthUser.id
        token.name = oauthUser.name
        token.email = oauthUser.email
        token.picture = oauthUser.image
        return token
      }

      const credentialUser = user as TokenUser | undefined
      if (credentialUser?.sessionId) {
        token.sessionId = credentialUser.sessionId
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
})
