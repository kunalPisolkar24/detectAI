import type { ProfileFormValues } from "@/features/settings/schemas/types"
import type { UserProfile } from "@/features/settings/types"

export interface ProfileFormProps {
  initialValues: ProfileFormValues
  onSubmit: (values: ProfileFormValues) => void
  onCancel: () => void
  isPending: boolean
  errorMessage: string | null
}

export interface ProfileSummaryProps {
  user: UserProfile
  onEdit: () => void
}
