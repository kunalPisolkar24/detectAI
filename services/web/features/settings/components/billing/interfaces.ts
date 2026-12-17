import type { PaymentAddressFormValues } from "@/features/settings/schemas/types"
import type { Usage } from "@/lib/users/types"

export interface UsageStatsProps {
  usage: Usage
}

export interface PlanCardProps {
  usage: Usage
  onUpgrade: () => void
}

export interface PaymentAddressDetailsProps {
  lines: string[]
}

export interface PaymentAddressCountrySelectProps {
  value: string
  onChange: (code: string) => void
  disabled?: boolean
}

export interface PaymentAddressFormProps {
  initialValues: PaymentAddressFormValues
  onSubmit: (values: PaymentAddressFormValues) => void
  onCancel: () => void
  isPending: boolean
  errorMessage: string | null
}

export interface PaymentAddressDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  initialValues: PaymentAddressFormValues
  onSubmit: (values: PaymentAddressFormValues) => void
  isPending: boolean
  errorMessage: string | null
}
