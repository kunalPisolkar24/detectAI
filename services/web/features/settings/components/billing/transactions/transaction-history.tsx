"use client"

import { Loader2 } from "lucide-react"
import { useEffect, useMemo, useState } from "react"

import { Button } from "@/components/ui/button"
import { ErrorPill } from "@/components/ui/error-pill"
import { INVOICE_DOWNLOAD_ERROR } from "@/features/settings/hooks/constants"
import { useInvoiceDownload } from "@/features/settings/hooks/use-invoice-download"
import { useMe } from "@/features/settings/hooks/use-me"
import { useTransactions } from "@/features/settings/hooks/use-transactions"
import { fromDateKey, toDateKey } from "@/features/settings/utils/date-key"
import type {
  TransactionFilters,
  TransactionPaginationState,
} from "@/features/settings/types"

import { transactionColumns } from "./columns"
import {
  DEFAULT_TRANSACTION_PAGE_SIZE,
  TRANSACTION_SEARCH_DEBOUNCE_MS,
  TRANSACTION_STATUSES,
} from "./constants"
import { TransactionFilters as TransactionFiltersBar } from "./transaction-filters"
import { TransactionPagination } from "./transaction-pagination"
import { TransactionsTable } from "./transactions-table"

export function TransactionHistory() {
  const meQuery = useMe()
  const createdAt = meQuery.data?.createdAt ? new Date(meQuery.data.createdAt) : undefined
  const minDate =
    createdAt && !Number.isNaN(createdAt.getTime())
      ? fromDateKey(toDateKey(createdAt))
      : undefined

  const [searchInput, setSearchInput] = useState("")
  const [debouncedSearch, setDebouncedSearch] = useState("")
  const [statuses, setStatuses] = useState<string[]>([...TRANSACTION_STATUSES])
  const [billedFrom, setBilledFrom] = useState("")
  const [billedTo, setBilledTo] = useState("")
  const [pagination, setPagination] = useState<TransactionPaginationState>({
    pageIndex: 0,
    pageSize: DEFAULT_TRANSACTION_PAGE_SIZE,
  })

  useEffect(() => {
    const timeout = setTimeout(() => {
      setDebouncedSearch(searchInput.trim())
    }, TRANSACTION_SEARCH_DEBOUNCE_MS)
    return () => clearTimeout(timeout)
  }, [searchInput])

  const dateRangeInvalid = Boolean(billedFrom && billedTo && billedFrom >= billedTo)
  const hasActiveFilters =
    searchInput.trim() !== "" ||
    statuses.length !== TRANSACTION_STATUSES.length ||
    billedFrom !== "" ||
    billedTo !== ""

  const filters = useMemo<TransactionFilters>(
    () => ({ invoiceContains: debouncedSearch, statuses, billedFrom, billedTo }),
    [debouncedSearch, statuses, billedFrom, billedTo],
  )

  const { transactions, totalCount, isPending, error, refetch, isRefetching } = useTransactions(
    filters,
    pagination,
    !dateRangeInvalid && statuses.length > 0,
  )
  const invoiceDownload = useInvoiceDownload()

  const columns = useMemo(
    () =>
      transactionColumns({
        onDownload: invoiceDownload.download,
        downloadingId: invoiceDownload.downloadingId,
      }),
    [invoiceDownload.download, invoiceDownload.downloadingId],
  )

  function resetToFirstPage() {
    setPagination((current) => ({ ...current, pageIndex: 0 }))
  }

  function handleSearchChange(value: string) {
    setSearchInput(value)
    resetToFirstPage()
  }

  function handleStatusesChange(next: string[]) {
    setStatuses(next)
    resetToFirstPage()
  }

  function handleBilledFromChange(value: string) {
    setBilledFrom(value)
    resetToFirstPage()
  }

  function handleBilledToChange(value: string) {
    setBilledTo(value)
    resetToFirstPage()
  }

  function resetFilters() {
    setSearchInput("")
    setDebouncedSearch("")
    setStatuses([...TRANSACTION_STATUSES])
    setBilledFrom("")
    setBilledTo("")
    resetToFirstPage()
  }

  const pageCount = Math.max(1, Math.ceil(totalCount / pagination.pageSize))
  const rangeStart = totalCount === 0 ? 0 : pagination.pageIndex * pagination.pageSize + 1
  const rangeEnd = Math.min(totalCount, (pagination.pageIndex + 1) * pagination.pageSize)

  return (
    <div className="rounded-xl border bg-card p-4 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h3 className="text-base font-semibold">Transaction history</h3>
          <p className="text-sm text-muted-foreground">Your billed payments and invoices.</p>
        </div>
        {isRefetching && !isPending ? (
          <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
            Updating
          </span>
        ) : null}
      </div>

      <div className="mt-4 space-y-4">
        <TransactionFiltersBar
          search={searchInput}
          onSearchChange={handleSearchChange}
          statuses={statuses}
          onStatusesChange={handleStatusesChange}
          billedFrom={billedFrom}
          onBilledFromChange={handleBilledFromChange}
          billedTo={billedTo}
          onBilledToChange={handleBilledToChange}
          minDate={minDate}
        />

        {dateRangeInvalid ? (
          <p role="alert" className="text-sm text-destructive">
            Start date must be before the end date.
          </p>
        ) : statuses.length === 0 ? (
          <div className="flex flex-col items-center gap-2 rounded-md border border-dashed px-4 py-10 text-center">
            <p className="text-sm font-medium">No statuses selected.</p>
            <p className="text-sm text-muted-foreground">
              Choose at least one status in Filters, or clear filters to see all.
            </p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="mt-2"
              onClick={resetFilters}
            >
              Clear filters
            </Button>
          </div>
        ) : isPending ? (
          <p className="text-sm text-muted-foreground">Loading transactions...</p>
        ) : error ? (
          <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
            Unable to load transactions.
          </ErrorPill>
        ) : totalCount === 0 ? (
          <div className="flex flex-col items-center gap-2 rounded-md border border-dashed px-4 py-10 text-center">
            <p className="text-sm font-medium">
              {hasActiveFilters ? "No transactions match your filters." : "No transactions yet."}
            </p>
            <p className="text-sm text-muted-foreground">
              {hasActiveFilters
                ? "Try a different search or clear the filters."
                : "Payments for your subscription will appear here."}
            </p>
            {hasActiveFilters ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="mt-2"
                onClick={resetFilters}
              >
                Clear filters
              </Button>
            ) : null}
          </div>
        ) : (
          <>
            <TransactionsTable
              columns={columns}
              data={transactions}
              pageIndex={pagination.pageIndex}
              pageSize={pagination.pageSize}
              totalCount={totalCount}
              onPaginationChange={setPagination}
              emptyState="No transactions found."
            />
            <TransactionPagination
              pageIndex={pagination.pageIndex}
              pageCount={pageCount}
              pageSize={pagination.pageSize}
              rangeStart={rangeStart}
              rangeEnd={rangeEnd}
              totalCount={totalCount}
              onPageIndexChange={(pageIndex) =>
                setPagination((current) => ({ ...current, pageIndex }))
              }
              onPageSizeChange={(pageSize) =>
                setPagination((current) => ({ ...current, pageSize, pageIndex: 0 }))
              }
            />
          </>
        )}

        {invoiceDownload.downloadError ? (
          <p className="text-sm text-destructive">{INVOICE_DOWNLOAD_ERROR}</p>
        ) : null}
      </div>
    </div>
  )
}
