"use client"

import type { CSSProperties } from "react"

import { Trash2 } from "lucide-react"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@/components/ui/drawer"
import { Spinner } from "@/components/ui/spinner"
import { useIsMobile } from "@/hooks/use-mobile"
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
  const isMobile = useIsMobile()

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && !isPending) onClose()
  }

  const description = (
    <>“{displayTitle(chat.title)}” would be deleted permanently and can’t be undone.</>
  )

  const error = errorMessage ? (
    <p
      role="alert"
      className={
        isMobile ? "px-6 text-sm text-destructive" : "text-sm text-destructive"
      }
    >
      {errorMessage}
    </p>
  ) : null

  const confirmButton = (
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
  )

  if (isMobile) {
    return (
      <Drawer open showSwipeHandle onOpenChange={handleOpenChange}>
        <DrawerContent style={{ "--drawer-inset": "12px" } as CSSProperties}>
          <DrawerHeader>
            <DrawerTitle>Delete this chat?</DrawerTitle>
            <DrawerDescription>{description}</DrawerDescription>
          </DrawerHeader>

          {error}

          <DrawerFooter>
            {confirmButton}
            <DrawerClose
              render={
                <Button type="button" variant="outline" disabled={isPending} />
              }
            >
              Cancel
            </DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    )
  }

  return (
    <AlertDialog open onOpenChange={handleOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete this chat?</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>

        {error}

        <AlertDialogFooter className="flex-row flex-wrap">
          {confirmButton}
          <AlertDialogCancel disabled={isPending}>Cancel</AlertDialogCancel>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
