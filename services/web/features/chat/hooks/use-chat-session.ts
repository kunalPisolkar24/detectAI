import { useCallback, useState } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

import {
  applyAnalysisEvent,
  createRunningAssistantMessage,
  failAnalysisMessage,
} from "../utils/apply-analysis-event"
import type { StreamAnalysisInput } from "../services/types"
import type { UseChatSessionReturn } from "./interfaces"
import { useAnalysisStream } from "./use-analysis-stream"

const STREAM_FAILED_MESSAGE = "Analysis failed. Please try again."

function isAbortError(error: unknown): boolean {
  return (
    (error instanceof DOMException && error.name === "AbortError") ||
    (typeof error === "object" &&
      error !== null &&
      "name" in error &&
      (error as { name?: unknown }).name === "AbortError")
  )
}

export function useChatSession(): UseChatSessionReturn {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [chatId, setChatId] = useState<string | undefined>(undefined)
  const { isRunning, run, cancel } = useAnalysisStream()

  const runFor = useCallback(
    async (assistantMessageId: string, submission: StreamAnalysisInput) => {
      const updateAssistant = (update: (message: ChatMessage) => ChatMessage) => {
        setMessages((current) =>
          current.map((message) =>
            message.id === assistantMessageId ? update(message) : message
          )
        )
      }

      try {
        await run(submission, (event) => {
          if (event.type === "accepted") {
            setChatId(event.chatId)
            return
          }
          updateAssistant((message) => applyAnalysisEvent(message, event))
        })
      } catch (error) {
        if (isAbortError(error)) {
          updateAssistant((message) => failAnalysisMessage(message, "cancelled"))
        } else {
          updateAssistant((message) =>
            failAnalysisMessage(
              message,
              "failed",
              error instanceof Error ? error.message : STREAM_FAILED_MESSAGE
            )
          )
        }
      }
    },
    [run]
  )

  const submit = useCallback(
    (submission: MessageSubmission) => {
      if (isRunning) return

      const userMessageId = crypto.randomUUID()
      const assistantMessageId = crypto.randomUUID()

      setMessages((current) => [
        ...current,
        { id: userMessageId, role: "user", content: submission.text },
        createRunningAssistantMessage(assistantMessageId, userMessageId, submission.model),
      ])

      void runFor(assistantMessageId, {
        ...submission,
        chatId,
        userMessageId,
        assistantMessageId,
      })
    },
    [isRunning, runFor, chatId]
  )

  const retry = useCallback(
    (messageId: string) => {
      if (isRunning) return

      const assistant = messages.find((message) => message.id === messageId)
      if (
        !assistant ||
        assistant.role !== "assistant" ||
        (assistant.status !== "failed" && assistant.status !== "cancelled") ||
        !assistant.sourceMessageId ||
        !assistant.progress
      ) {
        return
      }

      const source = messages.find((message) => message.id === assistant.sourceMessageId)
      if (!source || !source.content) return

      const model = assistant.progress.model
      setMessages((current) =>
        current.map((message) =>
          message.id === assistant.id
            ? createRunningAssistantMessage(assistant.id, assistant.sourceMessageId!, model)
            : message
        )
      )

      void runFor(assistant.id, {
        text: source.content,
        model,
        chatId,
        userMessageId: assistant.sourceMessageId,
        assistantMessageId: assistant.id,
      })
    },
    [isRunning, messages, runFor, chatId]
  )

  return { messages, chatId, isAnalyzing: isRunning, submit, cancelAnalysis: cancel, retry }
}
