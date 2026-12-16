import { formatDate } from "@/features/settings/utils/format-date"
import {
  FREE_PLAN_ID,
  PREMIUM_PLAN_ID,
  SCHEDULED_ACTION_CANCEL,
  UPGRADE_TEXT,
} from "@/features/upgrade/constants"
import type { UpgradeViewModel } from "@/features/upgrade/types"
import { toSubscriptionStatus } from "@/features/upgrade/utils/subscription-status"
import type { Subscription, Usage } from "@/lib/users/types"

export interface ToUpgradeViewInput {
  usage: Usage
  subscription: Subscription | null
}

export function toUpgradeView({ usage, subscription }: ToUpgradeViewInput): UpgradeViewModel {
  return {
    currentPlanId: usage.premium ? PREMIUM_PLAN_ID : FREE_PLAN_ID,
    status: subscription ? toSubscriptionStatus(subscription.status) : null,
    scheduledCancellationDate:
      subscription?.scheduledAction === SCHEDULED_ACTION_CANCEL
        ? (formatDate(subscription.scheduledEffectiveAt) ?? UPGRADE_TEXT.periodEndFallback)
        : null,
  }
}
