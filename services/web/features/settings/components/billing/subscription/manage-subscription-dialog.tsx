"use client"

import { Ban, Pause, Play, Undo2, type LucideIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import type { ManageSubscriptionDialogProps } from "@/features/settings/components/billing/subscription/interfaces"
import { ManageSubscriptionForm } from "@/features/settings/components/billing/subscription/manage-subscription-form"
import type {
  SubscriptionActionKind,
  SubscriptionActionOption,
} from "@/features/settings/utils/billing/subscription-state"

const ACTION_ICONS: Record<SubscriptionActionKind, LucideIcon> = {
  pause: Pause,
  resume: Play,
  cancel: Ban,
  removeScheduledChange: Undo2,
}

function ActionOptionButton({
  option,
  disabled,
  onSelect,
}: {
  option: SubscriptionActionOption
  disabled: boolean
  onSelect: (option: SubscriptionActionOption) => void
}) {
  const Icon = ACTION_ICONS[option.kind]

  return (
    <Button
      type="button"
      variant="outline"
      size="account"
      disabled={disabled}
      onClick={() => onSelect(option)}
      className="w-full text-left whitespace-normal"
    >
      <Icon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-medium">{option.title}</span>
        <span className="text-xs font-normal text-muted-foreground">{option.description}</span>
      </span>
    </Button>
  )
}

export function ManageSubscriptionDialog({
  open,
  onOpenChange,
  step,
  actions,
  selectedOption,
  timing,
  onTimingChange,
  pauseResume,
  onPauseResumeChange,
  resumeWhen,
  onResumeWhenChange,
  resumeDateKey,
  onResumeDateChange,
  canSubmit,
  isSubmitting,
  errorMessage,
  onSelectAction,
  onBack,
  onConfirm,
}: ManageSubscriptionDialogProps) {
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (isSubmitting) return
        onOpenChange(next)
      }}
    >
      <DialogContent showCloseButton={false} className="max-h-dvh overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Manage subscription</DialogTitle>
          <DialogDescription>
            {step === "configure" && selectedOption
              ? selectedOption.description
              : "Choose what happens to your subscription."}
          </DialogDescription>
        </DialogHeader>

        {step === "choose" ? (
          <>
            <div className="space-y-2">
              {actions.map((option) => (
                <ActionOptionButton
                  key={option.kind}
                  option={option}
                  disabled={isSubmitting}
                  onSelect={onSelectAction}
                />
              ))}
            </div>
            <DialogFooter className="flex-row flex-wrap">
              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenChange(false)}
                disabled={isSubmitting}
              >
                Cancel
              </Button>
            </DialogFooter>
          </>
        ) : selectedOption ? (
          <ManageSubscriptionForm
            option={selectedOption}
            timing={timing}
            onTimingChange={onTimingChange}
            pauseResume={pauseResume}
            onPauseResumeChange={onPauseResumeChange}
            resumeWhen={resumeWhen}
            onResumeWhenChange={onResumeWhenChange}
            resumeDateKey={resumeDateKey}
            onResumeDateChange={onResumeDateChange}
            canSubmit={canSubmit}
            isSubmitting={isSubmitting}
            errorMessage={errorMessage}
            onBack={onBack}
            onConfirm={onConfirm}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
