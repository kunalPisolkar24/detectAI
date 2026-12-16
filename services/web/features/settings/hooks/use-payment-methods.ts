"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import type { PaymentMethodsResponse } from "@/features/settings/hooks/types"
import type { PaymentMethod } from "@/lib/users/types"

export function paymentMethodSignature(method: PaymentMethod): string {
  return `${method.id}|${method.savedAt ?? ""}`
}

export function usePaymentMethods() {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ["payment-methods"],
    staleTime: 60_000,
    queryFn: (): Promise<PaymentMethod[]> =>
      fetchAuthedJson<PaymentMethodsResponse>("/api/payment-methods", queryClient).then(
        (data) => data.paymentMethods,
      ),
  })

  return {
    paymentMethods: query.data ?? [],
    isPending: query.isPending,
    error: query.error,
    refetch: () => void query.refetch(),
    isRefetching: query.isFetching,
  }
}
