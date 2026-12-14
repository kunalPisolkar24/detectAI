import type { useTurnstile } from "@/features/auth/hooks/use-turnstile"

export type CredentialsAuthIntent = "login" | "signup"

export type CredentialsAuthValues = {
  email: string
  password: string
  confirmPassword?: string
  firstName?: string
  lastName?: string
  turnstileToken: string
}

export type TurnstileState = ReturnType<typeof useTurnstile>
