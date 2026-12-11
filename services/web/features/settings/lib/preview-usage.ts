import type { UsageView } from "@/features/settings/types/settings"

const CHANGE_EVENT = "preview-usage-change"
const DAILY_LIMIT = 100

type PreviewUsageRecord = {
  dailyCount: number
  totalCount: number
  day: string
  premium: boolean
}

const memoryRecords = new Map<string, PreviewUsageRecord>()

function storageKey(userId: string): string {
  return `preview:settings-usage:${userId}`
}

function scopeFor(userId: string | null | undefined): string {
  return userId && userId.trim() ? userId : "default"
}

function todayKey(): string {
  return new Date().toISOString().slice(0, 10)
}

function emptyRecord(): PreviewUsageRecord {
  return { dailyCount: 0, totalCount: 0, day: todayKey(), premium: false }
}

function isRecord(value: unknown): value is PreviewUsageRecord {
  if (!value || typeof value !== "object") return false
  const record = value as Record<string, unknown>
  return (
    typeof record.dailyCount === "number" &&
    typeof record.totalCount === "number" &&
    typeof record.day === "string" &&
    typeof record.premium === "boolean"
  )
}

function readStoredRecord(scope: string): PreviewUsageRecord | null {
  try {
    const raw = localStorage.getItem(storageKey(scope))
    if (!raw) return null
    const parsed: unknown = JSON.parse(raw)
    return isRecord(parsed) ? parsed : null
  } catch {
    return null
  }
}

function readRecord(scope: string): PreviewUsageRecord {
  const stored = memoryRecords.get(scope) ?? readStoredRecord(scope)
  const record = stored ?? emptyRecord()

  if (record.day === todayKey()) return record

  const rolled = { ...record, dailyCount: 0, day: todayKey() }
  writeRecord(scope, rolled, false)
  return rolled
}

function writeRecord(scope: string, record: PreviewUsageRecord, notify: boolean): void {
  memoryRecords.set(scope, record)
  try {
    localStorage.setItem(storageKey(scope), JSON.stringify(record))
  } catch {
    // Storage can be unavailable (private mode, quota); the in-memory
    // record above keeps the current tab consistent.
  }
  if (notify) {
    try {
      window.dispatchEvent(new CustomEvent(CHANGE_EVENT))
    } catch {
      // No window (SSR); subscribers only exist in the browser.
    }
  }
}

function toUsageView(record: PreviewUsageRecord): UsageView {
  if (record.premium) {
    return {
      dailyCount: record.dailyCount,
      totalCount: record.totalCount,
      remaining: 0,
      dailyLimit: 0,
      premium: true,
    }
  }
  return {
    dailyCount: record.dailyCount,
    totalCount: record.totalCount,
    remaining: Math.max(DAILY_LIMIT - record.dailyCount, 0),
    dailyLimit: DAILY_LIMIT,
    premium: false,
  }
}

export function getPreviewUsage(userId?: string | null): UsageView {
  if (typeof window === "undefined") {
    return toUsageView(emptyRecord())
  }
  return toUsageView(readRecord(scopeFor(userId)))
}

export function incrementPreviewUsage(userId?: string | null): UsageView {
  const scope = scopeFor(userId)
  const record = readRecord(scope)
  const next: PreviewUsageRecord = {
    ...record,
    dailyCount: record.dailyCount + 1,
    totalCount: record.totalCount + 1,
  }
  writeRecord(scope, next, true)
  return toUsageView(next)
}

export function setPreviewPremium(userId: string | null | undefined, premium: boolean): UsageView {
  const scope = scopeFor(userId)
  const next: PreviewUsageRecord = { ...readRecord(scope), premium }
  writeRecord(scope, next, true)
  return toUsageView(next)
}

export function subscribePreviewUsage(
  callback: (usage: UsageView) => void,
  userId?: string | null,
): () => void {
  if (typeof window === "undefined") return () => {}

  const handler = () => callback(getPreviewUsage(userId))
  window.addEventListener(CHANGE_EVENT, handler)
  window.addEventListener("storage", handler)
  return () => {
    window.removeEventListener(CHANGE_EVENT, handler)
    window.removeEventListener("storage", handler)
  }
}
