import type { Metadata } from "next";
import "./globals.css";
import { AppShell } from "@/components/layout/AppShell";
import { I18nProvider } from "@/lib/I18nContext";
import { AuthProvider } from "@/lib/AuthContext";

export const metadata: Metadata = {
  title: "ChatPDF - Chat with your documents",
  description: "Upload PDFs, DOCXs, and TXTs — ask questions, get summaries, generate quizzes using AI",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="h-full">
      <body className="h-full flex flex-col overflow-hidden">
        <I18nProvider>
          <AuthProvider>
            <AppShell>{children}</AppShell>
          </AuthProvider>
        </I18nProvider>
      </body>
    </html>
  );
}
