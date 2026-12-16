import { createContext, useContext } from "react";

type Sidebar = { isMobile: boolean; openMobile: boolean; setOpenMobile: (open: boolean) => void };

export const SidebarContext = createContext<Sidebar | null>(null);

export function useSidebar() {
  const context = useContext(SidebarContext);
  if (!context) throw new Error("useSidebar must be used within a SidebarProvider.");
  return context;
}
