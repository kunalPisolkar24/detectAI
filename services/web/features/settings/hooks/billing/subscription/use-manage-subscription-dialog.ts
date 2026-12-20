"use client"

import { useMemo, useState } from "react"

import type {
  SubscriptionActionOption,
  UseManageSubscriptionDialogOptions,
  UseManageSubscriptionDialogReturn,
} from "@/features/settings/hooks/billing/subscription/interfaces"
import type {
  ManageSubscriptionStep,
  PauseResumeChoice,
  ResumeWhen,
  SubscriptionActionKind,
  SubscriptionTiming,
} from "@/features/settings/hooks/billing/subscription/types"
import { useSubscriptionManagement } from "@/features/settings/hooks/billing/subscription/use-subscription-management"
import type { SubscriptionManagementInput } from "@/features/settings/schemas/types"
import {
  fromDateKey,
  toDateKey,
} from "@/features/settings/utils/date-key"
import { getSubscriptionActions } from "@/features/settings/utils/billing/subscription-state"
import type { Subscription } from "@/lib/users/types"

export function useManageSubscriptionDialog({
  subscription,
}: UseManageSubscriptionDialogOptions): UseManageSubscriptionDialogReturn {
  const { submitManagement, isSubmitting, errorMessage, reset } = useSubscriptionManagement()
  const [isOpen, setIsOpen] = useState(false)
  const [step, setStep] = useState<ManageSubscriptionStep>("choose")
  const [selectedKind, setSelectedKind] = useState<SubscriptionActionKind | null>(null)
  const [timing, setTiming] = useState<SubscriptionTiming>("next_billing_period")
  const [pauseResume, setPauseResume] = useState<PauseResumeChoice>("manual")
  const [resumeWhen, setResumeWhen] = useState<ResumeWhen>("now")
  const [resumeDateKey, setResumeDateKey] = useState<string | null>(null)

  const actions = useMemo(() => getSubscriptionActions(subscription), [subscription])
  const selectedOption =
    actions.find((action) => action.kind === selectedKind) ?? null

  const canSubmit = resolveCanSubmit(selectedOption, pauseResume, resumeWhen, resumeDateKey)

  function openManage() {
    reset()
    setStep("choose")
    setSelectedKind(null)
    setIsOpen(true)
  }

  function handleOpenChange(open: boolean) {
    if (isSubmitting) return
    setIsOpen(open)
    if (!open) {
      setStep("choose")
      setSelectedKind(null)
    }
  }

  function selectAction(option: SubscriptionActionOption) {
    reset()
    setSelectedKind(option.kind)
    setTiming(option.cancelTiming === "immediate-only" ? "immediately" : "next_billing_period")
    setPauseResume("manual")
    setResumeWhen(option.resumeMode === "date-only" ? "date" : "now")
    setResumeDateKey(resolveInitialResumeDate(option, subscription))
    setStep("configure")
  }

  function goBack() {
    if (isSubmitting) return
    reset()
    setStep("choose")
    setSelectedKind(null)
  }

  function handleConfirm() {
    if (!selectedOption || !canSubmit) return

    const input = buildInput(selectedOption, timing, pauseResume, resumeWhen, resumeDateKey)
    if (!input) return

    submitManagement(input, {
      onSuccess: () => {
        setIsOpen(false)
        setStep("choose")
        setSelectedKind(null)
      },
    })
  }

  return {
    open: isOpen,
    onOpenChange: handleOpenChange,
    step,
    actions,
    selectedOption,
    timing,
    onTimingChange: setTiming,
    pauseResume,
    onPauseResumeChange: setPauseResume,
    resumeWhen,
    onResumeWhenChange: setResumeWhen,
    resumeDateKey,
    onResumeDateChange: setResumeDateKey,
    canSubmit,
    isSubmitting,
    errorMessage,
    onOpenManage: openManage,
    onSelectAction: selectAction,
    onBack: goBack,
    onConfirm: handleConfirm,
  }
}

function resolveInitialResumeDate(
  option: SubscriptionActionOption,
  subscription: Subscription | null,
): string | null {
  if (!subscription) return null

  if (option.kind === "resume" && option.resumeMode === "date-only" && subscription.scheduledResumeAt) {
    return toDateKey(new Date(subscription.scheduledResumeAt))
  }

  if (option.kind === "resume" && option.resumeMode === "now-or-date" && subscription.scheduledAction === "resume" && subscription.scheduledEffectiveAt) {
    return toDateKey(new Date(subscription.scheduledEffectiveAt))
  }

  return null
}

function resolveCanSubmit(
  option: SubscriptionActionOption | null,
  pauseResume: PauseResumeChoice,
  resumeWhen: ResumeWhen,
  resumeDateKey: string | null,
): boolean {
  if (!option) return false

  if (option.kind === "pause") return pauseResume === "manual" || Boolean(resumeDateKey)
  if (option.kind === "resume") {
    return resumeWhen === "date" ? Boolean(resumeDateKey) : true
  }

  return true
}

function buildInput(
  option: SubscriptionActionOption,
  timing: SubscriptionTiming,
  pauseResume: PauseResumeChoice,
  resumeWhen: ResumeWhen,
  resumeDateKey: string | null,
): SubscriptionManagementInput | null {
  switch (option.kind) {
    case "cancel":
      return { action: "cancel", effectiveFrom: timing }
    case "pause": {
      if (pauseResume !== "date") return { action: "pause", effectiveFrom: timing }

      const resumeDate = resumeDateKey ? fromDateKey(resumeDateKey) : undefined
      if (!resumeDate) return null
      return { action: "pause", effectiveFrom: timing, resumeAt: resumeDate.toISOString() }
    }
    case "resume": {
      if (resumeWhen !== "date") return { action: "resume", immediately: true }

      const resumeDate = resumeDateKey ? fromDateKey(resumeDateKey) : undefined
      if (!resumeDate) return null
      return { action: "resume", immediately: false, at: resumeDate.toISOString() }
    }
    case "removeScheduledChange":
      return { action: "removeScheduledChange" }
  }
}
