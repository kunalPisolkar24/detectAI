type SidebarHistoryProps = {
  collapsed?: boolean
}

export function SidebarHistory({ collapsed = false }: SidebarHistoryProps) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden py-2">
      {collapsed ? (
        <div className="flex justify-center pt-2">
          <span className="h-px w-8 bg-border/60" />
        </div>
      ) : (
        <p className="px-4 py-1 text-[11px] font-bold uppercase tracking-widest text-muted-foreground">
          Recent Chats
        </p>
      )}
    </div>
  )
}
