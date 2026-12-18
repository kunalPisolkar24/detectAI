"use client"

import Link from "next/link"

import { cn } from "@/lib/utils"

type SidebarHistoryItemProps = {
  id: string
  title: string
  isActive: boolean
  onNavigate?: () => void
}

export function SidebarHistoryItem({ id, title, isActive, onNavigate }: SidebarHistoryItemProps) {
  return (
    <Link
      href={`/chat/${id}`}
      onClick={onNavigate}
      aria-current={isActive ? "page" : undefined}
      className={cn(
        "block truncate rounded-md px-3 py-1.5 text-sm text-sidebar-foreground/80 transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground",
        isActive && "bg-sidebar-accent font-medium text-sidebar-accent-foreground",
      )}
    >
      {title}
    </Link>
  )
}
