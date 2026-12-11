"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useSession } from "next-auth/react"

import {
  PreviewAccountNotFoundError,
  updatePreviewAccount,
} from "@/features/auth/lib/preview-accounts"
import type { ProfileFormValues } from "@/features/settings/schemas/profile-form"
import { publicEnv } from "@/lib/config/public-env"

const PREVIEW_NOT_FOUND_MESSAGE =
  "Preview account not found in this browser. Sign in again to continue editing."
const COMING_SOON_MESSAGE = "Profile editing is coming soon."

export function useUpdateProfile() {
  const queryClient = useQueryClient()
  const { data: session, update } = useSession()
  const isPreview = publicEnv.envType === "preview"
  const email = session?.user?.email ?? null

  const mutation = useMutation({
    retry: false,
    mutationFn: async (values: ProfileFormValues): Promise<void> => {
      if (!isPreview) throw new Error(COMING_SOON_MESSAGE)
      if (!email) throw new Error(PREVIEW_NOT_FOUND_MESSAGE)

      try {
        await updatePreviewAccount(email, values)
      } catch (error) {
        if (error instanceof PreviewAccountNotFoundError) {
          throw new Error(PREVIEW_NOT_FOUND_MESSAGE)
        }
        throw error
      }

      await update({ name: `${values.firstName} ${values.lastName}`.trim() })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me"] })
    },
  })

  return {
    updateProfile: mutation.mutate,
    isPending: mutation.isPending,
    errorMessage: mutation.error?.message ?? null,
    reset: mutation.reset,
    isEditable: isPreview,
  }
}
