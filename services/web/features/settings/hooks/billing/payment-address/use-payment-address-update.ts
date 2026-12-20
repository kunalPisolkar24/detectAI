"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"

import { toast } from "@/components/ui/toast"
import { PAYMENT_ADDRESS_UPDATE_TEXT } from "@/features/settings/hooks/billing/payment-address/errors"
import type { UsePaymentAddressUpdateReturn } from "@/features/settings/hooks/billing/payment-address/interfaces"
import type { PaymentAddressFormValues } from "@/features/settings/schemas/types"
import { updatePaymentAddress } from "@/features/settings/services/billing/payment-address"
import { AuthedFetchError } from "@/features/settings/services/query-fetcher"
import type { Subscription } from "@/lib/users/types"

export function usePaymentAddressUpdate(): UsePaymentAddressUpdateReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (values: PaymentAddressFormValues): Promise<Subscription> =>
      updatePaymentAddress(queryClient, values),
    onSuccess: (subscription) => {
      queryClient.setQueryData<Subscription | null>(["subscription"], subscription)
      toast.add({
        title: PAYMENT_ADDRESS_UPDATE_TEXT.successTitle,
        description: PAYMENT_ADDRESS_UPDATE_TEXT.successDescription,
        type: "success",
      })
    },
  })

  const errorMessage =
    mutation.error instanceof AuthedFetchError && mutation.error.code === "invalid_argument"
      ? PAYMENT_ADDRESS_UPDATE_TEXT.invalidDescription
      : mutation.error
        ? PAYMENT_ADDRESS_UPDATE_TEXT.failedDescription
        : null

  return {
    updateAddress: mutation.mutate,
    isUpdating: mutation.isPending,
    errorMessage,
    reset: mutation.reset,
  }
}
