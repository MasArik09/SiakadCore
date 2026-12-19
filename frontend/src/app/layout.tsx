import type { Metadata } from "next";
import { JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";
import { AppProviders } from "@/components/auth-provider";
import "./globals.css";

const plusJakarta = Plus_Jakarta_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700", "800"],
  variable: "--font-sans",
  display: "swap",
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: "SiakadCore — Portal Akademik Multi-Tenant",
  description:
    "Platform ERP Akademik multi-tenant dengan isolasi PostgreSQL RLS dan mesin KRS konkurensi tinggi.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html
      lang="id"
      className={`${plusJakarta.variable} ${jetbrainsMono.variable}`}
    >
      <body className="min-h-screen bg-[#f4f6fa] font-sans text-slate-900 antialiased selection:bg-indigo-100 selection:text-indigo-900">
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}
