import { useCallback, useEffect } from "react"

import { useRouter } from "next/navigation"

import { useQueryClient } from "@tanstack/react-query"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"
import { STREAM_FAILED_MESSAGE } from "@/features/chat/hooks/constants"
import type { UseChatSessionOptions, UseChatSessionReturn } from "@/features/chat/hooks/interfaces"
import { useAcceptedChatId } from "@/features/chat/hooks/conversation/use-accepted-chat-id"
import { useAnalysisStream } from "@/features/chat/hooks/conversation/use-analysis-stream"
import { useChatHistory } from "@/features/chat/hooks/conversation/use-chat-history"
import { useChatHistoryCache } from "@/features/chat/hooks/conversation/use-chat-history-cache"
import { useLocalMessages } from "@/features/chat/hooks/conversation/use-local-messages"
import type { StreamAnalysisInput } from "@/features/chat/services/types"
import {
  applyAnalysisEvent,
  createRunningAssistantMessage,
  failAnalysisMessage,
} from "@/features/chat/utils/analysis/apply-analysis-event"
import { chatRoute } from "@/features/chat/utils/chat-route"
import { findRetrySubmission } from "@/features/chat/utils/find-retry-submission"
import { isAbortError } from "@/features/chat/utils/errors/is-abort-error"

export function useChatSession(options?: UseChatSessionOptions): UseChatSessionReturn {
  const propChatId = options?.chatId
  const router = useRouter()
  const queryClient = useQueryClient()

  const {
    messages: localMessages,
    messagesRef: localMessagesRef,
    appendMessages: appendLocalMessages,
    updateMessage: updateLocalMessage,
    reset: resetLocalMessages,
  } = useLocalMessages()
  const {
    acceptedChatIdRef,
    effectiveChatId,
    accept: acceptChatId,
    reset: resetAcceptedChatId,
  } = useAcceptedChatId(propChatId)
  const { appendMessages: appendToCache, updateMessage: updateInCache, seedChat } =
    useChatHistoryCache()
  const history = useChatHistory(propChatId)
  const { isRunning, run, cancel } = useAnalysisStream()

  const messages = propChatId ? history.messages : localMessages

  // The router can preserve this instance across /chat/[id] -> /chat
  // navigation; a missing chatId always means a brand-new chat.
  useEffect(() => {
    if (propChatId === undefined) {
      resetLocalMessages()
      resetAcceptedChatId()
    }
  }, [propChatId, resetLocalMessages, resetAcceptedChatId])

  const appendMessages = useCallback(
    (newMessages: ChatMessage[]) => {
      if (propChatId) {
        appendToCache(propChatId, newMessages)
      } else {
        appendLocalMessages(newMessages)
      }
    },
    [propChatId, appendToCache, appendLocalMessages],
  )

  const updateAssistantMessage = useCallback(
    (assistantMessageId: string, update: (message: ChatMessage) => ChatMessage) => {
      if (propChatId) {
        updateInCache(propChatId, assistantMessageId, update)
      } else {
        updateLocalMessage(assistantMessageId, update)
      }
    },
    [propChatId, updateInCache, updateLocalMessage],
  )

  const runFor = useCallback(
    async (
      assistantMessageId: string,
      submission: StreamAnalysisInput,
      onAccepted?: (chatId: string) => void,
    ) => {
      try {
        await run(submission, (event) => {
          if (event.type === "accepted") {
            acceptChatId(event.chatId)
            void queryClient.invalidateQueries({ queryKey: ["chat-list"] })
            if (event.userMessageId !== submission.userMessageId) {
              updateAssistantMessage(assistantMessageId, (message) => ({
                ...message,
                sourceMessageId: event.userMessageId,
              }))
              updateAssistantMessage(submission.userMessageId, (message) => ({
                ...message,
                id: event.userMessageId,
              }))
            }
            onAccepted?.(event.chatId)
            return
          }
          if (event.type === "final" || event.type === "error") {
            void queryClient.invalidateQueries({ queryKey: ["usage"] })
          }
          updateAssistantMessage(assistantMessageId, (message) =>
            applyAnalysisEvent(message, event),
          )
        })
      } catch (error) {
        if (isAbortError(error)) {
          updateAssistantMessage(assistantMessageId, (message) =>
            failAnalysisMessage(message, "cancelled"),
          )
        } else {
          updateAssistantMessage(assistantMessageId, (message) =>
            failAnalysisMessage(
              message,
              "failed",
              error instanceof Error ? error.message : STREAM_FAILED_MESSAGE,
            ),
          )
        }
      }
    },
    [run, updateAssistantMessage, queryClient, acceptChatId],
  )

  const submit = useCallback(
    (submission: MessageSubmission) => {
      if (isRunning) return

      const userMessageId = crypto.randomUUID()
      const assistantMessageId = crypto.randomUUID()
      const isNewChat = !effectiveChatId

      appendMessages([
        { id: userMessageId, role: "user", content: submission.text },
        createRunningAssistantMessage(assistantMessageId, userMessageId, submission.model),
      ])

      void (async () => {
        await runFor(assistantMessageId, {
          ...submission,
          chatId: effectiveChatId,
          userMessageId,
          assistantMessageId,
        })
        if (isNewChat && acceptedChatIdRef.current) {
          const newChatId = acceptedChatIdRef.current
          seedChat(newChatId, localMessagesRef.current)
          router.replace(chatRoute(newChatId))
        }
      })()
    },
    [
      isRunning,
      runFor,
      appendMessages,
      effectiveChatId,
      acceptedChatIdRef,
      seedChat,
      localMessagesRef,
      router,
    ],
  )

  const retry = useCallback(
    (messageId: string) => {
      if (isRunning) return

      const submission = findRetrySubmission(messages, messageId)
      if (!submission) return

      updateAssistantMessage(submission.assistantMessageId, () =>
        createRunningAssistantMessage(
          submission.assistantMessageId,
          submission.sourceMessageId,
          submission.model,
        ),
      )

      void runFor(submission.assistantMessageId, {
        text: submission.text,
        model: submission.model,
        chatId: effectiveChatId,
        userMessageId: submission.sourceMessageId,
        assistantMessageId: submission.assistantMessageId,
      })
    },
    [isRunning, messages, runFor, updateAssistantMessage, effectiveChatId],
  )

  return {
    messages,
    chatId: effectiveChatId,
    isPending: propChatId ? history.isPending : false,
    loadError: propChatId ? history.loadError : null,
    hasOlder: history.hasOlder,
    isLoadingOlder: history.isLoadingOlder,
    loadOlder: history.loadOlder,
    isAnalyzing: isRunning,
    submit,
    cancelAnalysis: cancel,
    retry,
  }
}
