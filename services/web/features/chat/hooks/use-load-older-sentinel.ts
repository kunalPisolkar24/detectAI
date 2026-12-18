"use client"

import { useEffect, useRef } from "react"

type UseLoadOlderSentinelOptions = {
  enabled: boolean
  onLoadOlder?: () => void
}

export function useLoadOlderSentinel({ enabled, onLoadOlder }: UseLoadOlderSentinelOptions) {
  const sentinelRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const element = sentinelRef.current
    if (!element || !enabled || !onLoadOlder) return

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          onLoadOlder()
        }
      },
      { rootMargin: "240px" },
    )
    observer.observe(element)
    return () => observer.disconnect()
  }, [enabled, onLoadOlder])

  return sentinelRef
}
