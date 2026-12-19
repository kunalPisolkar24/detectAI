import { useCallback, useEffect, useRef, useState } from "react"

import { useRouter } from "next/navigation"

import type { InfiniteData, QueryClient } from "@tanstack/react-query"
import { useQueryClient } from "@tanstack/react-query"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

import type { ChatHistoryPage, StreamAnalysisInput } from "../services/types"
import {
  applyAnalysisEvent,
  createRunningAssistantMessage,
  failAnalysisMessage,
} from "../utils/apply-analysis-event"
import type { UseChatSessionOptions, UseChatSessionReturn } from "./interfaces"
import { useAnalysisStream } from "./use-analysis-stream"
import { useChatHistory } from "./use-chat-history"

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

function appendToCache(
  queryClient: QueryClient,
  chatId: string,
  newMessages: ChatMessage[],
): void {
  queryClient.setQueryData<InfiniteData<ChatHistoryPage>>(["chat", chatId], (old) => {
    if (!old) {
      return { pages: [{ messages: newMessages }], pageParams: [undefined] }
    }
    const [firstPage, ...restPages] = old.pages
    return {
      pages: [
        { ...firstPage, messages: [...firstPage.messages, ...newMessages] },
        ...restPages,
      ],
      pageParams: old.pageParams,
    }
  })
}

function updateInCache(
  queryClient: QueryClient,
  chatId: string,
  messageId: string,
  update: (message: ChatMessage) => ChatMessage,
): void {
  queryClient.setQueryData<InfiniteData<ChatHistoryPage>>(["chat", chatId], (old) =>
    old
      ? {
          ...old,
          pages: old.pages.map((page) => ({
            ...page,
            messages: page.messages.map((message) =>
              message.id === messageId ? update(message) : message,
            ),
          })),
        }
      : old,
  )
}

export function useChatSession(options?: UseChatSessionOptions): UseChatSessionReturn {
  const propChatId = options?.chatId
  const router = useRouter()
  const queryClient = useQueryClient()

  const [localMessages, setLocalMessages] = useState<ChatMessage[]>([])
  const localMessagesRef = useRef<ChatMessage[]>([])
  const [acceptedChatId, setAcceptedChatId] = useState<string | undefined>(undefined)
  const acceptedChatIdRef = useRef<string | undefined>(undefined)

  const history = useChatHistory(propChatId)
  const { isRunning, run, cancel } = useAnalysisStream()

  const effectiveChatId = propChatId ?? acceptedChatId
  const messages = propChatId ? history.messages : localMessages

  // The router can preserve this instance across /chat/[id] -> /chat
  // navigation; a missing chatId always means a brand-new chat.
  useEffect(() => {
    if (propChatId === undefined) {
      localMessagesRef.current = []
      setLocalMessages([])
      acceptedChatIdRef.current = undefined
      setAcceptedChatId(undefined)
    }
  }, [propChatId])

  const setLocal = useCallback((updater: (current: ChatMessage[]) => ChatMessage[]) => {
    const next = updater(localMessagesRef.current)
    localMessagesRef.current = next
    setLocalMessages(next)
  }, [])

  const appendMessages = useCallback(
    (newMessages: ChatMessage[]) => {
      if (propChatId) {
        appendToCache(queryClient, propChatId, newMessages)
      } else {
        setLocal((current) => [...current, ...newMessages])
      }
    },
    [propChatId, queryClient, setLocal],
  )

  const updateAssistantMessage = useCallback(
    (assistantMessageId: string, update: (message: ChatMessage) => ChatMessage) => {
      if (propChatId) {
        updateInCache(queryClient, propChatId, assistantMessageId, update)
      } else {
        setLocal((current) =>
          current.map((message) =>
            message.id === assistantMessageId ? update(message) : message,
          ),
        )
      }
    },
    [propChatId, queryClient, setLocal],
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
            acceptedChatIdRef.current = event.chatId
            setAcceptedChatId(event.chatId)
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
    [run, updateAssistantMessage, queryClient],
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
          queryClient.setQueryData<InfiniteData<ChatHistoryPage>>(["chat", newChatId], {
            pages: [{ messages: localMessagesRef.current }],
            pageParams: [undefined],
          })
          router.replace(`/chat/${newChatId}`)
        }
      })()
    },
    [isRunning, runFor, appendMessages, effectiveChatId, queryClient, router],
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
      updateAssistantMessage(assistant.id, () =>
        createRunningAssistantMessage(assistant.id, assistant.sourceMessageId!, model),
      )

      void runFor(assistant.id, {
        text: source.content,
        model,
        chatId: effectiveChatId,
        userMessageId: assistant.sourceMessageId,
        assistantMessageId: assistant.id,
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
