import { MobileSidebar, Sidebar } from "@/features/chat/components/layout"

export default function MainLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex h-screen w-full overflow-hidden bg-background">
      <Sidebar />
      <div className="flex h-full min-w-0 flex-1 flex-col overflow-hidden">
        <MobileSidebar />
        {children}
      </div>
    </div>
  )
}
