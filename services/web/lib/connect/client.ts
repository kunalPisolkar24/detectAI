import { ConnectError } from "./errors"
import type { CreateConnectClientOptions } from "./interfaces"
import type { ConnectClient, ConnectErrorPayload } from "./types"

export function createConnectClient({
  baseUrl,
  headers = {},
}: CreateConnectClientOptions): ConnectClient {
  const root = baseUrl.replace(/\/$/, "")

  return {
    async call<T>(
      procedure: string,
      body: object,
      extraHeaders: Record<string, string> = {},
    ): Promise<T> {
      const response = await fetch(`${root}${procedure}`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1",
          ...headers,
          ...extraHeaders,
        },
        body: JSON.stringify(body),
        cache: "no-store",
      })

      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as ConnectErrorPayload | null
        throw new ConnectError(
          payload?.code ?? "unknown",
          payload?.message ?? `service returned ${response.status}`,
          response.status,
          response.headers.get("oauth-error") ?? undefined,
        )
      }

      return (await response.json()) as T
    },
  }
}
