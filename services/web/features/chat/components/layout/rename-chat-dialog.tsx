"use client"

import { useState } from "react"
import type { FormEvent } from "react"

import { Save } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Spinner } from "@/components/ui/spinner"
import { MAX_CHAT_TITLE_LENGTH } from "@/features/chat/constants"
import { toValidChatTitle } from "@/features/chat/utils/chat-title"
import type { ChatSummary } from "@/lib/users/types"

type RenameChatDialogProps = {
  chat: ChatSummary
  isPending: boolean
  errorMessage: string | null
  onClose: () => void
  onSubmit: (title: string) => void
}

export function RenameChatDialog({
  chat,
  isPending,
  errorMessage,
  onClose,
  onSubmit,
}: RenameChatDialogProps) {
  const [draftTitle, setDraftTitle] = useState(chat.title)

  const validTitle = toValidChatTitle(draftTitle)
  const canSubmit = validTitle !== null && validTitle !== chat.title && !isPending

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (canSubmit) onSubmit(validTitle)
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !isPending) onClose()
      }}
    >
      <DialogContent>
        <form onSubmit={handleSubmit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Rename chat</DialogTitle>
            <DialogDescription>
              Pick a new title for this chat. It shows in your chat history.
            </DialogDescription>
          </DialogHeader>

          <div className="grid gap-2">
            <Label htmlFor="rename-chat-title">Title</Label>
            <Input
              id="rename-chat-title"
              value={draftTitle}
              onChange={(event) => setDraftTitle(event.target.value)}
              onFocus={(event) => event.target.select()}
              autoFocus
              disabled={isPending}
              maxLength={MAX_CHAT_TITLE_LENGTH + 50}
              aria-describedby="rename-chat-title-hint"
            />
            <p
              id="rename-chat-title-hint"
              className="text-xs text-muted-foreground"
            >
              {[...draftTitle.trim()].length}/{MAX_CHAT_TITLE_LENGTH}
            </p>
          </div>

          {errorMessage ? (
            <p role="alert" className="text-sm text-destructive">
              {errorMessage}
            </p>
          ) : null}

          <DialogFooter className="flex-row flex-wrap">
            <Button type="submit" variant="brand" size="compact" disabled={!canSubmit}>
              <Save className="size-5" aria-hidden="true" />
              <span className="inline-block translate-y-0.5">
                {isPending ? "Saving..." : "Save"}
              </span>
              {isPending ? <Spinner /> : null}
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              disabled={isPending}
            >
              Cancel
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
