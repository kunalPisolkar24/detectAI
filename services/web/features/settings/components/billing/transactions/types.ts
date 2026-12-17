import type { VariantProps } from "class-variance-authority"

import type { badgeVariants } from "@/components/ui/badge"

export type TransactionStatusBadgeVariant = NonNullable<
  VariantProps<typeof badgeVariants>["variant"]
>

export type TransactionFilters = {
  invoiceContains: string
  statuses: string[]
  billedFrom: string
  billedTo: string
}

export type TransactionPaginationState = {
  pageIndex: number
  pageSize: number
}
