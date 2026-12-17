"use client"

import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import type { TransactionsResponse } from "@/features/settings/hooks/types"
import type {
  TransactionFilters,
  TransactionPaginationState,
} from "@/features/settings/types"

function startOfDayISO(date: string): string {
  return `${date}T00:00:00.000Z`
}

function endOfDayExclusiveISO(date: string): string {
  const nextDay = new Date(`${date}T00:00:00.000Z`)
  nextDay.setUTCDate(nextDay.getUTCDate() + 1)
  return nextDay.toISOString()
}

export function useTransactions(
  filters: TransactionFilters,
  pagination: TransactionPaginationState,
  enabled = true,
) {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: [
      "transactions",
      filters.invoiceContains,
      filters.statuses.join(","),
      filters.billedFrom,
      filters.billedTo,
      pagination.pageIndex,
      pagination.pageSize,
    ],
    staleTime: 60_000,
    enabled,
    placeholderData: keepPreviousData,
    queryFn: async (): Promise<TransactionsResponse> => {
      const params = new URLSearchParams({
        offset: String(pagination.pageIndex * pagination.pageSize),
        pageSize: String(pagination.pageSize),
      })
      filters.statuses.forEach((status) => params.append("statuses", status))
      const invoiceContains = filters.invoiceContains.trim()
      if (invoiceContains) params.set("invoiceContains", invoiceContains)
      if (filters.billedFrom) params.set("billedFrom", startOfDayISO(filters.billedFrom))
      if (filters.billedTo) params.set("billedTo", endOfDayExclusiveISO(filters.billedTo))
      return fetchAuthedJson<TransactionsResponse>(
        `/api/transactions?${params.toString()}`,
        queryClient,
      )
    },
  })

  return {
    transactions: query.data?.transactions ?? [],
    totalCount: query.data?.totalCount ?? 0,
    isPending: query.isPending,
    error: query.error,
    refetch: () => void query.refetch(),
    isRefetching: query.isFetching,
  }
}
