import type {
  ManageSubscriptionStep,
  PauseResumeChoice,
  ResumeWhen,
  SubscriptionTiming,
} from "@/features/settings/hooks/billing/types"
import type { PaymentAddressFormValues } from "@/features/settings/schemas/types"
import type { Subscription, Usage } from "@/lib/users/types"
import type {
  SubscriptionActionOption,
  SubscriptionDisplay,
} from "@/features/settings/utils/billing/subscription-state"

export interface UsageStatsProps {
  usage: Usage
}

export interface PlanCardProps {
  usage: Usage
  subscription: Subscription | null
  display: SubscriptionDisplay
  onUpgrade: () => void
  onManageSubscription: () => void
  manageDialog: ManageSubscriptionDialogProps
}

export interface ManageSubscriptionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  step: ManageSubscriptionStep
  actions: SubscriptionActionOption[]
  selectedOption: SubscriptionActionOption | null
  timing: SubscriptionTiming
  onTimingChange: (timing: SubscriptionTiming) => void
  pauseResume: PauseResumeChoice
  onPauseResumeChange: (choice: PauseResumeChoice) => void
  resumeWhen: ResumeWhen
  onResumeWhenChange: (when: ResumeWhen) => void
  resumeDateKey: string | null
  onResumeDateChange: (dateKey: string | null) => void
  canSubmit: boolean
  isSubmitting: boolean
  errorMessage: string | null
  onSelectAction: (option: SubscriptionActionOption) => void
  onBack: () => void
  onConfirm: () => void
}

export interface ManageSubscriptionFormProps {
  option: SubscriptionActionOption
  timing: SubscriptionTiming
  onTimingChange: (timing: SubscriptionTiming) => void
  pauseResume: PauseResumeChoice
  onPauseResumeChange: (choice: PauseResumeChoice) => void
  resumeWhen: ResumeWhen
  onResumeWhenChange: (when: ResumeWhen) => void
  resumeDateKey: string | null
  onResumeDateChange: (dateKey: string | null) => void
  canSubmit: boolean
  isSubmitting: boolean
  errorMessage: string | null
  onBack: () => void
  onConfirm: () => void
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
