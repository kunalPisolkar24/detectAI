"use client"

import { Loader2 } from "lucide-react"

import { ErrorPill } from "@/components/ui/error-pill"
import { INVOICE_DOWNLOAD_ERROR } from "@/features/settings/hooks/constants"
import { useTransactionHistory } from "@/features/settings/hooks/use-transaction-history"

import { TransactionEmptyState } from "./transaction-empty-state"
import { TransactionFilters as TransactionFiltersBar } from "./transaction-filters"
import { TransactionPagination } from "./transaction-pagination"
import { TransactionsTable } from "./transactions-table"

export function TransactionHistory() {
  const {
    minDate,
    searchInput,
    statuses,
    billedFrom,
    billedTo,
    dateRangeInvalid,
    hasActiveFilters,
    onSearchChange,
    onStatusesChange,
    onBilledFromChange,
    onBilledToChange,
    onResetFilters,
    transactions,
    totalCount,
    isPending,
    error,
    refetch,
    isRefetching,
    columns,
    pageIndex,
    pageSize,
    pageCount,
    rangeStart,
    rangeEnd,
    onPaginationChange,
    onPageIndexChange,
    onPageSizeChange,
    downloadError,
  } = useTransactionHistory()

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
          onSearchChange={onSearchChange}
          statuses={statuses}
          onStatusesChange={onStatusesChange}
          billedFrom={billedFrom}
          onBilledFromChange={onBilledFromChange}
          billedTo={billedTo}
          onBilledToChange={onBilledToChange}
          minDate={minDate}
        />

        {dateRangeInvalid ? (
          <p role="alert" className="text-sm text-destructive">
            Start date must be before the end date.
          </p>
        ) : statuses.length === 0 ? (
          <TransactionEmptyState
            title="No statuses selected."
            description="Choose at least one status in Filters, or clear filters to see all."
            actionLabel="Clear filters"
            onAction={onResetFilters}
          />
        ) : isPending ? (
          <p className="text-sm text-muted-foreground">Loading transactions...</p>
        ) : error ? (
          <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
            Unable to load transactions.
          </ErrorPill>
        ) : totalCount === 0 ? (
          <TransactionEmptyState
            title={hasActiveFilters ? "No transactions match your filters." : "No transactions yet."}
            description={
              hasActiveFilters
                ? "Try a different search or clear the filters."
                : "Payments for your subscription will appear here."
            }
            actionLabel={hasActiveFilters ? "Clear filters" : undefined}
            onAction={hasActiveFilters ? onResetFilters : undefined}
          />
        ) : (
          <>
            <TransactionsTable
              columns={columns}
              data={transactions}
              pageIndex={pageIndex}
              pageSize={pageSize}
              totalCount={totalCount}
              onPaginationChange={onPaginationChange}
              emptyState="No transactions found."
            />
            <TransactionPagination
              pageIndex={pageIndex}
              pageCount={pageCount}
              pageSize={pageSize}
              rangeStart={rangeStart}
              rangeEnd={rangeEnd}
              totalCount={totalCount}
              onPageIndexChange={onPageIndexChange}
              onPageSizeChange={onPageSizeChange}
            />
          </>
        )}

        {downloadError ? (
          <p className="text-sm text-destructive">{INVOICE_DOWNLOAD_ERROR}</p>
        ) : null}
      </div>
    </div>
  )
}
