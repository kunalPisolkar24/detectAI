"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useSession } from "next-auth/react"

import type { MeResponse } from "@/features/settings/hooks/interfaces"
import type { UseUpdateProfileReturn } from "@/features/settings/hooks/profile/interfaces"
import { AuthedFetchError, fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import type { ProfileFormValues } from "@/features/settings/schemas/types"
import type { UserProfile } from "@/features/settings/interfaces"

export function useUpdateProfile(): UseUpdateProfileReturn {
  const queryClient = useQueryClient()
  const { update } = useSession()

  const mutation = useMutation({
    retry: false,
    mutationFn: async (values: ProfileFormValues): Promise<UserProfile> => {
      const data = await fetchAuthedJson<MeResponse>("/api/me", queryClient, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(values),
      })
      return data.user
    },
    onSuccess: async (user) => {
      queryClient.setQueryData<UserProfile>(["me"], user)
      await update({ name: user.name })
    },
  })

  const errorMessage =
    mutation.error instanceof AuthedFetchError && mutation.error.code === "invalid_argument"
      ? "Please check your first and last name and try again."
      : mutation.error
        ? "Unable to save your profile. Please try again."
        : null

  return {
    updateProfile: mutation.mutate,
    isPending: mutation.isPending,
    errorMessage,
    reset: mutation.reset,
  }
}
