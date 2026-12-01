"use client"

import { PanelLeftClose, PanelLeftOpen } from "lucide-react"

import { Button } from "@/components/ui/button"

type SidebarCollapseToggleProps = {
  collapsed: boolean
  onToggle: () => void
}

export function SidebarCollapseToggle({
  collapsed,
  onToggle,
}: SidebarCollapseToggleProps) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      onClick={onToggle}
      aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
    >
      {collapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
    </Button>
  )
}
