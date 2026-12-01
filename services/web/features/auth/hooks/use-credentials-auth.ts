"use client"

import { useMutation } from "@tanstack/react-query"
import { signIn } from "next-auth/react"
import { useRouter } from "next/navigation"

import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import {
  createPreviewAccount,
  ensurePreviewAccount,
  PreviewAccountExistsError,
  PreviewInvalidPasswordError,
} from "@/features/auth/lib/preview-accounts"
import { publicEnv } from "@/lib/config/public-env"

type CredentialsAuthValues = {
  email: string
  password: string
  confirmPassword?: string
  firstName?: string
  lastName?: string
  turnstileToken: string
}

export function useCredentialsAuth(intent: "login" | "signup") {
  const router = useRouter()

  const mutation = useMutation({
    mutationFn: async (values: CredentialsAuthValues) => {
      let previewIdentity = {}

      if (publicEnv.envType === "preview") {
        try {
          const account =
            intent === "signup"
              ? await createPreviewAccount({
                  email: values.email,
                  password: values.password,
                  firstName: values.firstName ?? "",
                  lastName: values.lastName ?? "",
                })
              : await ensurePreviewAccount({ email: values.email, password: values.password })

          previewIdentity = {
            previewAccountId: account.id,
            previewAccountName: account.name,
          }
        } catch (error) {
          if (error instanceof PreviewAccountExistsError) {
            throw new Error(AUTH_ERROR_MESSAGES.email_taken)
          }
          if (error instanceof PreviewInvalidPasswordError) {
            throw new Error(AUTH_ERROR_MESSAGES.invalid_credentials)
          }
          throw error
        }
      }

      let result
      try {
        result = await signIn("credentials", {
          ...values,
          ...previewIdentity,
          intent,
          redirect: false,
        })
      } catch {
        throw new Error(AUTH_ERROR_MESSAGES.service_unavailable)
      }

      if (result?.error) {
        const code =
          result.code ??
          (result.error === "CredentialsSignin" ? "invalid_credentials" : "unknown")
        throw new Error(AUTH_ERROR_MESSAGES[code] ?? AUTH_ERROR_MESSAGES.unknown)
      }

      return result
    },
    retry: false,
    onSuccess: () => {
      router.replace("/chat")
    },
  })

  return {
    submit: mutation.mutate,
    isPending: mutation.isPending,
    errorMessage: mutation.error?.message ?? null,
  }
}
