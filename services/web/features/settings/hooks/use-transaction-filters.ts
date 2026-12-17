"use client"

import { useEffect, useMemo, useState } from "react"

import {
  TRANSACTION_SEARCH_DEBOUNCE_MS,
  TRANSACTION_STATUSES,
} from "@/features/settings/components/billing/transactions/constants"
import type { TransactionFilters } from "@/features/settings/components/billing/transactions/types"
import type { UseTransactionFiltersOptions } from "@/features/settings/hooks/interfaces"

export function useTransactionFilters({ onFiltersChanged }: UseTransactionFiltersOptions) {
  const [searchInput, setSearchInput] = useState("")
  const [debouncedSearch, setDebouncedSearch] = useState("")
  const [statuses, setStatuses] = useState<string[]>([...TRANSACTION_STATUSES])
  const [billedFrom, setBilledFrom] = useState("")
  const [billedTo, setBilledTo] = useState("")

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

  function handleSearchChange(value: string) {
    setSearchInput(value)
    onFiltersChanged()
  }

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
    setSearchInput("")
    setDebouncedSearch("")
    setStatuses([...TRANSACTION_STATUSES])
    setBilledFrom("")
    setBilledTo("")
    onFiltersChanged()
  }

  return {
    searchInput,
    statuses,
    billedFrom,
    billedTo,
    filters,
    dateRangeInvalid,
    hasActiveFilters,
    onSearchChange: handleSearchChange,
    onStatusesChange: handleStatusesChange,
    onBilledFromChange: handleBilledFromChange,
    onBilledToChange: handleBilledToChange,
    onResetFilters: resetFilters,
  }
}
