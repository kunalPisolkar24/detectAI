import { useCallback, useState } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

import {
  applyAnalysisEvent,
  createRunningAssistantMessage,
  failAnalysisMessage,
} from "../utils/apply-analysis-event"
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
  const { isRunning, run, cancel } = useAnalysisStream()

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

      const updateAssistant = (update: (message: ChatMessage) => ChatMessage) => {
        setMessages((current) =>
          current.map((message) =>
            message.id === assistantMessageId ? update(message) : message
          )
        )
      }

      void (async () => {
        try {
          await run(submission, (event) =>
            updateAssistant((message) => applyAnalysisEvent(message, event))
          )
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
      })()
    },
    [isRunning, run]
  )

  return { messages, isAnalyzing: isRunning, submit, cancelAnalysis: cancel }
}
