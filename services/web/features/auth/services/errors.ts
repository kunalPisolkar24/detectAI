import { CredentialsSignin } from "next-auth"

import type { LinkOAuthErrorKey } from "@/features/auth/services/types"
import { UsersServiceError } from "@/lib/users/errors"

export function fail(code: string): never {
  const error = new CredentialsSignin()
  error.message = `authentication failed: ${code}`
  // Expected failures are already shown in the UI; Auth.js otherwise dumps the stack.
  delete error.stack
  throw Object.assign(error, { code })
}

export function serviceFailure(error: unknown, registration: boolean): never {
  if (error instanceof UsersServiceError) {
    if (registration && error.code === "already_exists") fail("email_taken")
    if (!registration && (error.code === "unauthenticated" || error.code === "invalid_argument")) {
      fail("invalid_credentials")
    }
  }
  console.error("users service authentication failed", error)
  fail("service_unavailable")
}

export function oauthServiceFailure(error: unknown): never {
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

export function linkErrorKey(error: unknown): LinkOAuthErrorKey {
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
