import type { SessionSummary, Usage } from "@/lib/users/client"

export type SettingsSectionId = "profile" | "account" | "billing"

export type UserProfile = {
  id: string
  name: string
  firstName: string
  lastName: string
  email: string
  image: string | null
  createdAt: string | null
  emailVerified: boolean
}

export type UsageView = Usage

export type UserSession = {
  id: string
  createdAt: string | null
  lastSeenAt: string | null
  expiresAt: string | null
  ipAddress: string
  browser: string
  browserVersion: string
  os: string
  deviceType: string
  countryCode: string
  city: string
  current: boolean
}

export function toUserSession(summary: SessionSummary): UserSession {
  return {
    id: summary.id,
    createdAt: summary.createdAt ?? null,
    lastSeenAt: summary.lastSeenAt ?? null,
    expiresAt: summary.expiresAt ?? null,
    ipAddress: summary.ipAddress ?? "",
    browser: summary.browser ?? "",
    browserVersion: summary.browserVersion ?? "",
    os: summary.os ?? "",
    deviceType: summary.deviceType ?? "",
    countryCode: summary.countryCode ?? "",
    city: summary.city ?? "",
    current: summary.current ?? false,
  }
}
