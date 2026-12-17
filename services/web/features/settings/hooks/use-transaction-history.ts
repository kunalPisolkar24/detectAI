"use client"

import { useCallback, useMemo, useState } from "react"

import { transactionColumns } from "@/features/settings/components/billing/transactions/columns"
import { DEFAULT_TRANSACTION_PAGE_SIZE } from "@/features/settings/components/billing/transactions/constants"
import type { TransactionPaginationState } from "@/features/settings/components/billing/transactions/types"
import { useInvoiceDownload } from "@/features/settings/hooks/use-invoice-download"
import { useMe } from "@/features/settings/hooks/use-me"
import { useTransactionFilters } from "@/features/settings/hooks/use-transaction-filters"
import { useTransactions } from "@/features/settings/hooks/use-transactions"
import { fromDateKey, toDateKey } from "@/features/settings/utils/date-key"

export function useTransactionHistory() {
  const meQuery = useMe()
  const createdAt = meQuery.data?.createdAt ? new Date(meQuery.data.createdAt) : undefined
  const minDate =
    createdAt && !Number.isNaN(createdAt.getTime())
      ? fromDateKey(toDateKey(createdAt))
      : undefined

  const [pagination, setPagination] = useState<TransactionPaginationState>({
    pageIndex: 0,
    pageSize: DEFAULT_TRANSACTION_PAGE_SIZE,
  })

  const resetToFirstPage = useCallback(() => {
    setPagination((current) => ({ ...current, pageIndex: 0 }))
  }, [])

  const filtersState = useTransactionFilters({ onFiltersChanged: resetToFirstPage })

  const { transactions, totalCount, isPending, error, refetch, isRefetching } = useTransactions({
    filters: filtersState.filters,
    pagination,
    enabled: !filtersState.dateRangeInvalid && filtersState.statuses.length > 0,
  })
  const invoiceDownload = useInvoiceDownload()

  const columns = useMemo(
    () =>
      transactionColumns({
        onDownload: invoiceDownload.download,
        downloadingId: invoiceDownload.downloadingId,
      }),
    [invoiceDownload.download, invoiceDownload.downloadingId],
  )

  function handlePaginationChange(next: TransactionPaginationState) {
    setPagination(next)
  }

  function handlePageIndexChange(pageIndex: number) {
    setPagination((current) => ({ ...current, pageIndex }))
  }

  function handlePageSizeChange(pageSize: number) {
    setPagination((current) => ({ ...current, pageSize, pageIndex: 0 }))
  }

  const pageCount = Math.max(1, Math.ceil(totalCount / pagination.pageSize))
  const rangeStart = totalCount === 0 ? 0 : pagination.pageIndex * pagination.pageSize + 1
  const rangeEnd = Math.min(totalCount, (pagination.pageIndex + 1) * pagination.pageSize)

  return {
    minDate,
    searchInput: filtersState.searchInput,
    statuses: filtersState.statuses,
    billedFrom: filtersState.billedFrom,
    billedTo: filtersState.billedTo,
    dateRangeInvalid: filtersState.dateRangeInvalid,
    hasActiveFilters: filtersState.hasActiveFilters,
    onSearchChange: filtersState.onSearchChange,
    onStatusesChange: filtersState.onStatusesChange,
    onBilledFromChange: filtersState.onBilledFromChange,
    onBilledToChange: filtersState.onBilledToChange,
    onResetFilters: filtersState.onResetFilters,
    transactions,
    totalCount,
    isPending,
    error,
    refetch,
    isRefetching,
    columns,
    pageIndex: pagination.pageIndex,
    pageSize: pagination.pageSize,
    pageCount,
    rangeStart,
    rangeEnd,
    onPaginationChange: handlePaginationChange,
    onPageIndexChange: handlePageIndexChange,
    onPageSizeChange: handlePageSizeChange,
    downloadError: invoiceDownload.downloadError,
  }
}
