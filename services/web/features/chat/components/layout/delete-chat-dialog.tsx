"use client"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Trash2 } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import type { ChatSummary } from "@/lib/users/types"

const MAX_DISPLAY_TITLE_RUNES = 50

function displayTitle(title: string): string {
  const runes = [...title]
  return runes.length > MAX_DISPLAY_TITLE_RUNES
    ? `${runes.slice(0, MAX_DISPLAY_TITLE_RUNES).join("")}…`
    : title
}

type DeleteChatDialogProps = {
  chat: ChatSummary
  isPending: boolean
  errorMessage: string | null
  onClose: () => void
  onConfirm: () => void
}

export function DeleteChatDialog({
  chat,
  isPending,
  errorMessage,
  onClose,
  onConfirm,
}: DeleteChatDialogProps) {
  return (
    <AlertDialog
      open
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !isPending) onClose()
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete this chat?</AlertDialogTitle>
          <AlertDialogDescription>
            “{displayTitle(chat.title)}” would be deleted permanently and can’t
            be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>

        {errorMessage ? (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage}
          </p>
        ) : null}

        <AlertDialogFooter className="flex-row flex-wrap">
          <Button
            type="button"
            variant="destructive"
            onClick={onConfirm}
            disabled={isPending}
          >
            <Trash2 className="size-4" aria-hidden="true" />
            {isPending ? "Deleting..." : "Delete"}
            {isPending ? <Spinner /> : null}
          </Button>
          <AlertDialogCancel disabled={isPending}>Cancel</AlertDialogCancel>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
