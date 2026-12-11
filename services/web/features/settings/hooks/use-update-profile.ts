"use client"

import { useMutation } from "@tanstack/react-query"

import type { ProfileFormValues } from "@/features/settings/schemas/profile-form"

const COMING_SOON_MESSAGE = "Profile editing is coming soon."

export function useUpdateProfile() {
  const mutation = useMutation({
    retry: false,
    mutationFn: async (_values: ProfileFormValues): Promise<void> => {
      void _values
      throw new Error(COMING_SOON_MESSAGE)
    },
  })

  return {
    updateProfile: mutation.mutate,
    isPending: mutation.isPending,
    errorMessage: mutation.error?.message ?? null,
    reset: mutation.reset,
    isEditable: false,
  }
}
