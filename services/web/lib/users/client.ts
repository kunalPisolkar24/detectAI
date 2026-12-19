import { env } from "@/lib/config/env"
import { createConnectClient } from "@/lib/connect/client"
import { ConnectError } from "@/lib/connect/errors"

import {
  AUTH_PROCEDURES,
  CHATS_PROCEDURES,
  INFERENCE_PROCEDURES,
  PAYMENT_PROCEDURES,
  SUBSCRIPTION_EFFECTIVE_FROM,
  SUBSCRIPTION_ON_RESUME,
  USER_PROCEDURES,
} from "./constants"
import type {
  CancelSubscriptionInput,
  ListTransactionsInput,
  LoginInput,
  PauseSubscriptionInput,
  RegisterInput,
  ResumeSubscriptionInput,
  UpdatePaymentAddressInput,
  UpdateProfileInput,
} from "./interfaces"
import { UsersServiceError } from "./errors"
import type {
  AnalyzeDocumentInput,
  AuthSession,
  ClientInfo,
  ChatSummary,
  ChatSummaryResponse,
  GetChatHistoryResponse,
  InferenceAnalyzeEvent,
  ListChatsResponse,
  SaveAnalysisMessageInput,
  SaveUserMessageInput,
  LinkedAccount,
  ListLinkedAccountsResponse,
  ListPaymentMethodsResponse,
  ListTransactionsResponse,
  OAuthSignInInput,
  PaymentMethod,
  PaymentTransactionList,
  SessionSummary,
  Subscription,
  TransactionInvoiceURLResponse,
  SubscriptionResponse,
  Usage,
  UsageResponse,
  UsersServiceUser,
} from "./types"
import { clientHeaders } from "./utils/client-headers"
import { oauthBody } from "./utils/oauth-body"
import { toChatSummary } from "./utils/to-chat-summary"
import { toCount } from "./utils/to-count"
import { toLinkedAccounts } from "./utils/to-linked-accounts"
import { toPaymentMethods } from "./utils/to-payment-methods"
import { toSubscription } from "./utils/to-subscription"
import { toTransactions } from "./utils/to-transactions"

const client = createConnectClient({
  baseUrl: env.users.url,
  headers: { "x-api-key": env.users.apiKey },
})

async function call<T>(
  procedure: string,
  body: object,
  headers: Record<string, string> = {},
): Promise<T> {
  try {
    return await client.call<T>(procedure, body, headers)
  } catch (error) {
    if (error instanceof ConnectError) {
      throw new UsersServiceError(error.code, error.message, error.oauthError)
    }
    throw error
  }
}

export function register(
  input: RegisterInput,
  clientInfo?: ClientInfo,
): Promise<AuthSession> {
  return call<AuthSession>(
    `${AUTH_PROCEDURES}/Register`,
    {
      email: input.email,
      password: input.password,
      firstName: input.firstName,
      lastName: input.lastName,
    },
    clientHeaders(clientInfo),
  )
}

export function login(
  input: LoginInput,
  clientInfo?: ClientInfo,
): Promise<AuthSession> {
  return call<AuthSession>(
    `${AUTH_PROCEDURES}/Login`,
    {
      email: input.email,
      password: input.password,
    },
    clientHeaders(clientInfo),
  )
}

export function oauthSignIn(input: OAuthSignInInput, clientInfo?: ClientInfo): Promise<AuthSession> {
  return call<AuthSession>(`${AUTH_PROCEDURES}/OAuthSignIn`, oauthBody(input), clientHeaders(clientInfo))
}

export async function linkOAuthAccount(
  sessionId: string,
  input: OAuthSignInInput,
): Promise<LinkedAccount[]> {
  const response = await call<ListLinkedAccountsResponse>(
    `${USER_PROCEDURES}/LinkOAuthAccount`,
    oauthBody(input),
    { "X-Session-Id": sessionId },
  )
  return toLinkedAccounts(response)
}

export async function listLinkedAccounts(sessionId: string): Promise<LinkedAccount[]> {
  const response = await call<ListLinkedAccountsResponse>(
    `${USER_PROCEDURES}/ListLinkedAccounts`,
    {},
    { "X-Session-Id": sessionId },
  )
  return toLinkedAccounts(response)
}

export function getMe(sessionId: string): Promise<UsersServiceUser> {
  return call<UsersServiceUser>(`${USER_PROCEDURES}/GetMe`, {}, {
    "X-Session-Id": sessionId,
  })
}

export async function getUsage(sessionId: string): Promise<Usage> {
  const usage = await call<UsageResponse>(`${USER_PROCEDURES}/GetUsage`, {}, {
    "X-Session-Id": sessionId,
  })

  return {
    dailyCount: toCount(usage.dailyCount),
    totalCount: toCount(usage.totalCount),
    remaining: toCount(usage.remaining),
    dailyLimit: toCount(usage.dailyLimit),
    premium: usage.premium ?? false,
  }
}

export async function getSubscription(sessionId: string): Promise<Subscription | null> {
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/GetSubscription`,
    {},
    { "X-Session-Id": sessionId },
  )

  return response.subscription ? toSubscription(response.subscription) : null
}

export async function updatePaymentAddress(
  sessionId: string,
  input: UpdatePaymentAddressInput,
): Promise<Subscription> {
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/UpdatePaymentAddress`,
    {
      firstLine: input.firstLine,
      secondLine: input.secondLine,
      region: input.region,
      city: input.city,
      postalCode: input.postalCode,
      countryCode: input.countryCode,
    },
    { "X-Session-Id": sessionId },
  )

  if (!response.subscription) {
    throw new UsersServiceError("unavailable", "Unable to update payment address")
  }
  return toSubscription(response.subscription)
}

function subscriptionFromResponse(response: { subscription?: SubscriptionResponse }): Subscription {
  if (!response.subscription) {
    throw new UsersServiceError("unavailable", "Unable to update subscription")
  }
  return toSubscription(response.subscription)
}

export async function cancelSubscription(
  sessionId: string,
  input: CancelSubscriptionInput,
): Promise<Subscription> {
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/CancelSubscription`,
    { effectiveFrom: SUBSCRIPTION_EFFECTIVE_FROM[input.effectiveFrom] },
    { "X-Session-Id": sessionId },
  )
  return subscriptionFromResponse(response)
}

export async function pauseSubscription(
  sessionId: string,
  input: PauseSubscriptionInput,
): Promise<Subscription> {
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/PauseSubscription`,
    {
      effectiveFrom: SUBSCRIPTION_EFFECTIVE_FROM[input.effectiveFrom],
      resumeAt: input.resumeAt ?? undefined,
      onResume: SUBSCRIPTION_ON_RESUME[input.onResume ?? "start_new_billing_period"],
    },
    { "X-Session-Id": sessionId },
  )
  return subscriptionFromResponse(response)
}

export async function resumeSubscription(
  sessionId: string,
  input: ResumeSubscriptionInput,
): Promise<Subscription> {
  const onResume = SUBSCRIPTION_ON_RESUME[input.onResume ?? "start_new_billing_period"]
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/ResumeSubscription`,
    input.immediately ? { immediately: {}, onResume } : { at: input.at, onResume },
    { "X-Session-Id": sessionId },
  )
  return subscriptionFromResponse(response)
}

export async function removeScheduledChange(sessionId: string): Promise<Subscription> {
  const response = await call<{ subscription?: SubscriptionResponse }>(
    `${PAYMENT_PROCEDURES}/RemoveScheduledChange`,
    {},
    { "X-Session-Id": sessionId },
  )
  return subscriptionFromResponse(response)
}

export async function listPaymentMethods(
  sessionId: string,
  environment?: string,
): Promise<PaymentMethod[]> {
  const response = await call<ListPaymentMethodsResponse>(
    `${PAYMENT_PROCEDURES}/ListPaymentMethods`,
    { environment: environment ?? "" },
    { "X-Session-Id": sessionId },
  )

  return toPaymentMethods(response)
}

export async function getUpdatePaymentMethodTransaction(sessionId: string): Promise<string> {
  const response = await call<{ transactionId?: string }>(
    `${PAYMENT_PROCEDURES}/GetUpdatePaymentMethodTransaction`,
    {},
    { "X-Session-Id": sessionId },
  )

  return response.transactionId ?? ""
}

export async function listTransactions(
  sessionId: string,
  input: ListTransactionsInput,
  environment?: string,
): Promise<PaymentTransactionList> {
  const response = await call<ListTransactionsResponse>(
    `${PAYMENT_PROCEDURES}/ListTransactions`,
    {
      offset: input.offset,
      pageSize: input.pageSize,
      statuses: input.statuses ?? [],
      billedFrom: input.billedFrom ?? undefined,
      billedTo: input.billedTo ?? undefined,
      invoiceContains: input.invoiceContains ?? "",
      environment: environment ?? "",
    },
    { "X-Session-Id": sessionId },
  )

  return toTransactions(response)
}

export async function getTransactionInvoiceURL(
  sessionId: string,
  transactionId: string,
  environment?: string,
): Promise<{ url: string; expiresAt: string | null }> {
  const response = await call<TransactionInvoiceURLResponse>(
    `${PAYMENT_PROCEDURES}/GetTransactionInvoiceURL`,
    { transactionId, environment: environment ?? "" },
    { "X-Session-Id": sessionId },
  )

  return { url: response.url ?? "", expiresAt: response.expiresAt ?? null }
}

export function listSessions(
  sessionId: string,
): Promise<{ sessions: SessionSummary[] }> {
  return call<{ sessions: SessionSummary[] }>(
    `${USER_PROCEDURES}/ListSessions`,
    {},
    { "X-Session-Id": sessionId },
  )
}

export function updateProfile(
  sessionId: string,
  input: UpdateProfileInput,
): Promise<UsersServiceUser> {
  return call<UsersServiceUser>(
    `${USER_PROCEDURES}/UpdateProfile`,
    { firstName: input.firstName, lastName: input.lastName },
    { "X-Session-Id": sessionId },
  )
}

export function revokeSession(
  sessionId: string,
  targetSessionId: string,
): Promise<void> {
  return call<object>(
    `${USER_PROCEDURES}/RevokeSession`,
    { sessionId: targetSessionId },
    { "X-Session-Id": sessionId },
  ).then(() => undefined)
}

export async function logout(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/Logout`, {}, { "X-Session-Id": sessionId })
}

export async function logoutAll(sessionId: string): Promise<void> {
  await call<object>(`${USER_PROCEDURES}/LogoutAll`, {}, { "X-Session-Id": sessionId })
}

export async function* analyzeDocument(
  sessionId: string,
  input: AnalyzeDocumentInput,
  signal?: AbortSignal,
): AsyncGenerator<InferenceAnalyzeEvent> {
  try {
    for await (const event of client.stream<InferenceAnalyzeEvent>(
      `${INFERENCE_PROCEDURES}/AnalyzeDocument`,
      { text: input.text, modelId: input.modelId },
      { "X-Session-Id": sessionId },
      signal,
    )) {
      yield event
    }
  } catch (error) {
    if (error instanceof ConnectError) {
      throw new UsersServiceError(error.code, error.message, error.oauthError)
    }
    throw error
  }
}

export async function createChat(
  sessionId: string,
  initialMessage: string,
): Promise<{ id: string }> {
  return call<{ id: string }>(
    `${CHATS_PROCEDURES}/CreateChat`,
    { initialMessage },
    { "X-Session-Id": sessionId },
  )
}

export async function saveUserMessage(
  sessionId: string,
  input: SaveUserMessageInput,
): Promise<void> {
  await call<object>(
    `${CHATS_PROCEDURES}/SaveUserMessage`,
    { chatId: input.chatId, content: input.content, messageId: input.messageId },
    { "X-Session-Id": sessionId },
  )
}

export async function saveAnalysisMessage(
  sessionId: string,
  input: SaveAnalysisMessageInput,
): Promise<void> {
  await call<object>(
    `${CHATS_PROCEDURES}/SaveAnalysisMessage`,
    {
      chatId: input.chatId,
      messageId: input.messageId,
      state: input.state,
      model: input.model,
      sourceMessageId: input.sourceMessageId,
      error: input.error,
      analysis: input.result,
    },
    { "X-Session-Id": sessionId },
  )
}

export async function getChatHistory(
  sessionId: string,
  chatId: string,
  options?: { cursor?: string; limit?: number },
): Promise<GetChatHistoryResponse> {
  return call<GetChatHistoryResponse>(
    `${CHATS_PROCEDURES}/GetChatHistory`,
    { chatId, cursor: options?.cursor ?? "", limit: options?.limit ?? 50 },
    { "X-Session-Id": sessionId },
  )
}

export async function listChats(
  sessionId: string,
  options?: { limit?: number; cursor?: string },
): Promise<{ chats: ChatSummary[]; nextCursor: string }> {
  const response = await call<ListChatsResponse>(
    `${CHATS_PROCEDURES}/ListChats`,
    { limit: options?.limit ?? 50, cursor: options?.cursor ?? "" },
    { "X-Session-Id": sessionId },
  )

  return {
    chats: (response.chats ?? []).map(toChatSummary).filter((chat) => chat.id.length > 0),
    nextCursor: response.nextCursor ?? "",
  }
}

export async function renameChat(
  sessionId: string,
  chatId: string,
  title: string,
): Promise<ChatSummary> {
  const response = await call<ChatSummaryResponse>(
    `${CHATS_PROCEDURES}/RenameChat`,
    { chatId, title },
    { "X-Session-Id": sessionId },
  )

  return toChatSummary(response)
}

export async function deleteChat(sessionId: string, chatId: string): Promise<void> {
  await call<object>(
    `${CHATS_PROCEDURES}/DeleteChat`,
    { chatId },
    { "X-Session-Id": sessionId },
  )
}
