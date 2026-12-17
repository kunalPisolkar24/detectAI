"use client"

import { useState } from "react"
import { useSearchParams } from "next/navigation"

import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"

export function useAccountSection() {
  const searchParams = useSearchParams()
  // Captured once on mount so stripping link_error from the URL does not
  // clear it; unmounting on tab change discards it.
  const [linkError] = useState<string | null>(() => {
    const linkErrorParam = searchParams.get("link_error")
    if (!linkErrorParam) return null
    return AUTH_ERROR_MESSAGES[linkErrorParam] ?? AUTH_ERROR_MESSAGES.unknown
  })

  return { linkError }
}
