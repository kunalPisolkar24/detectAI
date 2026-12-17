"use client"

import { Search01Icon } from "@hugeicons/core-free-icons"

import { Input } from "@/components/ui/input"

import { TransactionFilterMenu } from "./transaction-filter-menu"
import type { TransactionFiltersProps } from "./interfaces"

export function TransactionFilters({
  search,
  onSearchChange,
  statuses,
  onStatusesChange,
  billedFrom,
  onBilledFromChange,
  billedTo,
  onBilledToChange,
  minDate,
  disabled,
}: TransactionFiltersProps) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
      <div className="w-full sm:min-w-44 sm:flex-1">
        <Input
          icon={Search01Icon}
          value={search}
          onChange={(event) => onSearchChange(event.target.value)}
          placeholder="Search invoice number"
          aria-label="Search invoice number"
          maxLength={100}
          disabled={disabled}
          className="w-full"
        />
      </div>
      <TransactionFilterMenu
        statuses={statuses}
        onStatusesChange={onStatusesChange}
        billedFrom={billedFrom}
        onBilledFromChange={onBilledFromChange}
        billedTo={billedTo}
        onBilledToChange={onBilledToChange}
        minDate={minDate}
        disabled={disabled}
      />
    </div>
  )
}
