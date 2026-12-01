import type { Metadata } from "next"

import { LoginForm } from "@/features/auth/components/login"
import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import { isPreview } from "@/lib/config/env"

export const instant = false

export const metadata: Metadata = {
  title: "Log in | Detect AI",
  description: "Sign in to your account",
}

type SearchParams = Promise<Record<string, string | string[] | undefined>>

function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value
}

function messageFor(code: string | undefined): string | null {
  if (!code) return null
  const message = AUTH_ERROR_MESSAGES[code]
  return typeof message === "string" ? message : AUTH_ERROR_MESSAGES.unknown
}

export default async function LoginPage({ searchParams }: { searchParams: SearchParams }) {
  const params = await searchParams
  const code = first(params.code)
  const errorType = first(params.error)
  const messageCode =
    code ?? (errorType === "OAuthCallbackError" ? "service_unavailable" : errorType)

  return (
    <LoginForm
      callbackUrl={first(params.callbackUrl)}
      initialError={messageFor(messageCode)}
      showSocial={!isPreview}
    />
  )
}
