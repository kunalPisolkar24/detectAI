import { UserMenu } from "./user-menu"

type SidebarFooterProps = {
  collapsed?: boolean
  onNavigate?: () => void
}

export function SidebarFooter({ collapsed = false, onNavigate }: SidebarFooterProps) {
  return (
    <div className="mt-auto shrink-0 border-t border-sidebar-border p-3">
      <UserMenu collapsed={collapsed} onNavigate={onNavigate} />
    </div>
  )
}
