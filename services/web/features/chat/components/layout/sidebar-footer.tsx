import { UserMenu } from "./user-menu"

type SidebarFooterProps = {
  collapsed?: boolean
}

export function SidebarFooter({ collapsed = false }: SidebarFooterProps) {
  return (
    <div className="mt-auto shrink-0 border-t border-sidebar-border p-3">
      <UserMenu collapsed={collapsed} />
    </div>
  )
}
