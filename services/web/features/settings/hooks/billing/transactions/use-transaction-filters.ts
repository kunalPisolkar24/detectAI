"use client"

import { useCallback, useMemo, useState } from "react"

import { TRANSACTION_STATUSES } from "@/features/settings/components/billing/transactions/constants"
import type { TransactionFilters } from "@/features/settings/components/billing/transactions/interfaces"
import type {
  UseTransactionFiltersOptions,
  UseTransactionFiltersReturn,
} from "@/features/settings/hooks/billing/transactions/interfaces"

export function useTransactionFilters({
  onFiltersChanged,
}: UseTransactionFiltersOptions): UseTransactionFiltersReturn {
  const [debouncedSearch, setDebouncedSearch] = useState("")
  const [resetNonce, setResetNonce] = useState(0)
  const [statuses, setStatuses] = useState<string[]>([...TRANSACTION_STATUSES])
  const [billedFrom, setBilledFrom] = useState("")
  const [billedTo, setBilledTo] = useState("")

  const dateRangeInvalid = Boolean(billedFrom && billedTo && billedFrom >= billedTo)
  const hasActiveFilters =
    debouncedSearch !== "" ||
    statuses.length !== TRANSACTION_STATUSES.length ||
    billedFrom !== "" ||
    billedTo !== ""

  const filters = useMemo<TransactionFilters>(
    () => ({ invoiceContains: debouncedSearch, statuses, billedFrom, billedTo }),
    [debouncedSearch, statuses, billedFrom, billedTo],
  )

  const handleDebouncedSearch = useCallback(
    (value: string) => {
      if (value === debouncedSearch) return
      setDebouncedSearch(value)
      onFiltersChanged()
    },
    [debouncedSearch, onFiltersChanged],
  )

  function handleStatusesChange(next: string[]) {
    setStatuses(next)
    onFiltersChanged()
  }

  function handleBilledFromChange(value: string) {
    setBilledFrom(value)
    onFiltersChanged()
  }

  function handleBilledToChange(value: string) {
    setBilledTo(value)
    onFiltersChanged()
  }

  function resetFilters() {
    setDebouncedSearch("")
    setResetNonce((current) => current + 1)
    setStatuses([...TRANSACTION_STATUSES])
    setBilledFrom("")
    setBilledTo("")
    onFiltersChanged()
  }

  return {
    resetNonce,
    statuses,
    billedFrom,
    billedTo,
    filters,
    dateRangeInvalid,
    hasActiveFilters,
    onSearchChange: handleDebouncedSearch,
    onStatusesChange: handleStatusesChange,
    onBilledFromChange: handleBilledFromChange,
    onBilledToChange: handleBilledToChange,
    onResetFilters: resetFilters,
  }
}
