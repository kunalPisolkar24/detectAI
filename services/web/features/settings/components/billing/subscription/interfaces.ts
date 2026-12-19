import type {
  ManageSubscriptionStep,
  PauseResumeChoice,
  ResumeWhen,
  SubscriptionTiming,
} from "@/features/settings/hooks/billing/subscription/types"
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
  isMobile: boolean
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
