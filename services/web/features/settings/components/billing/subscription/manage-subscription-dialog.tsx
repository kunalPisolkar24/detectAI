"use client"

import type { CSSProperties } from "react"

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
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@/components/ui/drawer"
import type { ManageSubscriptionDialogProps } from "@/features/settings/components/billing/subscription/interfaces"
import { ManageSubscriptionForm } from "@/features/settings/components/billing/subscription/manage-subscription-form"
import type {
  SubscriptionActionKind,
  SubscriptionActionOption,
} from "@/features/settings/utils/billing/subscription-state"
import { useIsMobile } from "@/hooks/use-mobile"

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
  const isMobile = useIsMobile()

  function handleOpenChange(next: boolean) {
    if (isSubmitting) return
    onOpenChange(next)
  }

  const descriptionText =
    step === "configure" && selectedOption
      ? selectedOption.description
      : "Choose what happens to your subscription."

  const actionButtons = actions.map((option) => (
    <ActionOptionButton
      key={option.kind}
      option={option}
      disabled={isSubmitting}
      onSelect={onSelectAction}
    />
  ))

  const cancelButton = (
    <Button
      type="button"
      variant="outline"
      onClick={() => onOpenChange(false)}
      disabled={isSubmitting}
    >
      Cancel
    </Button>
  )

  const configureForm = selectedOption ? (
    <ManageSubscriptionForm
      isMobile={isMobile ?? false}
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
  ) : null

  if (isMobile) {
    return (
      <Drawer open={open} showSwipeHandle onOpenChange={handleOpenChange}>
        <DrawerContent style={{ "--drawer-inset": "12px" } as CSSProperties}>
          <DrawerHeader>
            <DrawerTitle>Manage subscription</DrawerTitle>
            <DrawerDescription>{descriptionText}</DrawerDescription>
          </DrawerHeader>

          {step === "choose" ? (
            <>
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto px-6 pt-4">
                {actionButtons}
              </div>
              <DrawerFooter>{cancelButton}</DrawerFooter>
            </>
          ) : (
            configureForm
          )}
        </DrawerContent>
      </Drawer>
    )
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent showCloseButton={false} className="max-h-dvh overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Manage subscription</DialogTitle>
          <DialogDescription>{descriptionText}</DialogDescription>
        </DialogHeader>

        {step === "choose" ? (
          <>
            <div className="space-y-2">{actionButtons}</div>
            <DialogFooter className="flex-row flex-wrap">{cancelButton}</DialogFooter>
          </>
        ) : (
          configureForm
        )}
      </DialogContent>
    </Dialog>
  )
}
