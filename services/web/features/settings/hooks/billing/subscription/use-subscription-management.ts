"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"

import { toast } from "@/components/ui/toast"
import { SUBSCRIPTION_MANAGEMENT_TEXT } from "@/features/settings/hooks/billing/subscription/errors"
import type { UseSubscriptionManagementReturn } from "@/features/settings/hooks/billing/subscription/interfaces"
import type { SubscriptionManagementInput } from "@/features/settings/schemas/types"
import { submitSubscriptionManagement } from "@/features/settings/services/billing/subscription-management"
import { AuthedFetchError } from "@/features/settings/services/query-fetcher"
import type { Subscription } from "@/lib/users/types"

type SuccessText = {
  title: string
  description: string
}

function successText(input: SubscriptionManagementInput): SuccessText {
  const success = SUBSCRIPTION_MANAGEMENT_TEXT.success

  switch (input.action) {
    case "cancel":
      return input.effectiveFrom === "immediately" ? success.cancelImmediate : success.cancelScheduled
    case "pause":
      return input.effectiveFrom === "immediately" ? success.pauseImmediate : success.pauseScheduled
    case "resume":
      return input.immediately ? success.resumeImmediate : success.resumeScheduled
    case "removeScheduledChange":
      return success.removed
  }
}

export function useSubscriptionManagement(): UseSubscriptionManagementReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (input: SubscriptionManagementInput): Promise<Subscription> =>
      submitSubscriptionManagement(queryClient, input),
    onSuccess: (subscription, input) => {
      queryClient.setQueryData<Subscription | null>(["subscription"], subscription)
      void queryClient.invalidateQueries({ queryKey: ["usage"] })
      const text = successText(input)
      toast.add({
        title: text.title,
        description: text.description,
        type: "success",
      })
    },
  })

  const inputHasDate = (() => {
    const input = mutation.variables
    if (!input) return false
    if (input.action === "pause") return Boolean(input.resumeAt)
    if (input.action === "resume") return Boolean(input.at)
    return false
  })()

  const errorMessage =
    mutation.error instanceof AuthedFetchError && mutation.error.code === "failed_precondition"
      ? SUBSCRIPTION_MANAGEMENT_TEXT.lockedDescription
      : mutation.error instanceof AuthedFetchError && mutation.error.code === "invalid_argument"
        ? inputHasDate
          ? SUBSCRIPTION_MANAGEMENT_TEXT.invalidDescription
          : SUBSCRIPTION_MANAGEMENT_TEXT.invalidGenericDescription
        : mutation.error
          ? SUBSCRIPTION_MANAGEMENT_TEXT.failedDescription
          : null

  return {
    submitManagement: mutation.mutate,
    isSubmitting: mutation.isPending,
    errorMessage,
    reset: mutation.reset,
  }
}
