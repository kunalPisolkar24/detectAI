"use client"

import { useState } from "react"
import { Github01Icon, GoogleIcon } from "@hugeicons/core-free-icons"
import { HugeiconsIcon } from "@hugeicons/react"
import { signIn } from "next-auth/react"

import { Button } from "@/components/ui/button"
import { ErrorPill } from "@/components/ui/error-pill"
import { Spinner } from "@/components/ui/spinner"
import { AUTH_COPY, AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import type { OAuthProvider } from "@/lib/users/types"

import type { SocialButtonsProps } from "./interfaces"

export function SocialButtons({ callbackUrl }: SocialButtonsProps) {
  const [pending, setPending] = useState<OAuthProvider | null>(null)
  const [error, setError] = useState<string | null>(null)

  const start = (provider: OAuthProvider) => {
    setPending(provider)
    setError(null)
    void signIn(provider, { callbackUrl: callbackUrl ?? "/chat" })
      .catch(() => setError(AUTH_ERROR_MESSAGES.service_unavailable))
      .finally(() => setPending(null))
  }

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Button
          type="button"
          variant="outline"
          size="lg"
          className="w-full"
          disabled={pending !== null}
          onClick={() => start("google")}
        >
          <HugeiconsIcon
            icon={GoogleIcon}
            size={24}
            aria-hidden="true"
            className="size-6"
          />
          {pending === "google" ? AUTH_COPY.login.submitting : AUTH_COPY.social.google}
          {pending === "google" ? <Spinner className="size-5" /> : null}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="lg"
          className="w-full"
          disabled={pending !== null}
          onClick={() => start("github")}
        >
          <HugeiconsIcon
            icon={Github01Icon}
            size={24}
            aria-hidden="true"
            className="size-6"
          />
          {pending === "github" ? AUTH_COPY.login.submitting : AUTH_COPY.social.github}
          {pending === "github" ? <Spinner className="size-5" /> : null}
        </Button>
      </div>
      {error ? <ErrorPill>{error}</ErrorPill> : null}
    </div>
  )
}
