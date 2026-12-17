import type { UsersServiceError } from "./errors"

export interface RegisterInput {
  email: string
  password: string
  firstName: string
  lastName: string
}

export interface LoginInput {
  email: string
  password: string
}

export interface UpdateProfileInput {
  firstName: string
  lastName: string
}

export interface UpdatePaymentAddressInput {
  firstLine: string
  secondLine: string
  region: string
  city: string
  postalCode: string
  countryCode: string
}

export interface ListTransactionsInput {
  offset: number
  pageSize: number
  statuses?: string[]
  billedFrom?: string | null
  billedTo?: string | null
  invoiceContains?: string
}

export interface WithAuthOptions {
  onUsersError?: (error: UsersServiceError) => Response | null
}
