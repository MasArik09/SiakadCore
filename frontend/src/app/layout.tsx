import type { Metadata } from "next";
import { AppProviders } from "@/components/auth-provider";
import "./globals.css";

export const metadata: Metadata = {
  title: "SiakadCore — Multi-Tenant Academic ERP",
  description:
    "Multi-tenant Academic ERP with PostgreSQL Row-Level Security isolation and high-concurrency enrollment engine.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="id">
      <body className="min-h-screen antialiased">
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}
