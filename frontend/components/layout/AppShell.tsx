"use client";

import { usePathname } from "next/navigation";
import { useAuth } from "@/lib/AuthContext";
import { Header } from "./Header";
import { Sidebar } from "./Sidebar";
import { ResizablePanels } from "./ResizablePanels";
import { Loader2 } from "lucide-react";

const AUTH_ONLY_PATHS = ["/login", "/auth/callback"];

export function AppShell({ children }: { readonly children: React.ReactNode }) {
  const { loading } = useAuth();
  const pathname = usePathname();

  // Login/callback pages render bare (no shell)
  if (AUTH_ONLY_PATHS.some((p) => pathname.startsWith(p))) {
    return <>{children}</>;
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-full">
        <Loader2 className="w-6 h-6 text-violet-600 animate-spin" />
      </div>
    );
  }

  return (
    <div className="flex flex-col h-full overflow-hidden">
      <Header />
      <div className="flex-1 overflow-hidden">
        <ResizablePanels
          panels={[
            { id: "sidebar", defaultWidth: 220, minWidth: 52, children: <Sidebar /> },
            { id: "content", defaultWidth: 99999, minWidth: 300, children: children },
          ]}
        />
      </div>
    </div>
  );
}
