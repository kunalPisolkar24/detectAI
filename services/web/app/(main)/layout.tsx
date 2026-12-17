import { MobileSidebar, Sidebar } from "@/features/chat/components/layout"

export default function MainLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="app-shell flex h-dvh w-full min-w-0 overflow-hidden bg-background">
      <Sidebar />
      <div className="flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
        <MobileSidebar />
        {children}
      </div>
    </div>
  )
}
