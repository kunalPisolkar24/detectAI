import type { ClientInfo } from "@/lib/users/client"

function headerValue(headers: unknown, name: string): string | undefined {
  if (!headers || typeof headers !== "object") return undefined
  const getter = (headers as { get?: unknown }).get
  if (typeof getter === "function") {
    const value = (getter as (key: string) => string | null).call(headers, name)
    return value ?? undefined
  }
  const record = headers as Record<string, string | string[] | undefined>
  const value = record[name] ?? record[name.toLowerCase()]
  return Array.isArray(value) ? value[0] : value
}

// Extracts end-user IP/UA from an Auth.js callback request, mirroring the
// precedence the users service applies to forwarded headers.
export function clientInfoFromRequest(request: unknown): ClientInfo | undefined {
  if (!request || typeof request !== "object") return undefined
  const headers = (request as { headers?: unknown }).headers
  const forwardedFor = headerValue(headers, "x-forwarded-for")
  const ipAddress =
    headerValue(headers, "x-client-ip") ??
    forwardedFor?.split(",")[0]?.trim() ??
    headerValue(headers, "x-real-ip")
  const userAgent = headerValue(headers, "user-agent")
  if (!ipAddress && !userAgent) return undefined
  return { ipAddress, userAgent }
}
