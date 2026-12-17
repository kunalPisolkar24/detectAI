import type {
  TransactionFilters,
  TransactionPaginationState,
} from "@/features/settings/components/billing/transactions/types"

export interface UseTransactionsOptions {
  filters: TransactionFilters
  pagination: TransactionPaginationState
  enabled?: boolean
}

export interface PaymentMethodUpdateActivationOptions {
  previousSignature: string | null
}

export interface UseOpenPaymentMethodUpdateOptions {
  isBusy: boolean
}

export interface UseTransactionFiltersOptions {
  onFiltersChanged: () => void
}
