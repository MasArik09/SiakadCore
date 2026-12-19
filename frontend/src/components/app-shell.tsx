"use client";

import { useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowLeftRight,
  BookOpen,
  ClipboardCheck,
  CreditCard,
  FileCheck2,
  GraduationCap,
  LayoutDashboard,
  Loader2,
  LogOut,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import { demoSwitch, fetchDemoAccounts } from "@/lib/api";
import { formatRole, getCampusTheme, roleBadgeClass } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

const navItems = [
  { href: "/dashboard", label: "Dasbor & RLS", icon: LayoutDashboard },
  { href: "/curriculum", label: "Kurikulum & DAG", icon: BookOpen },
  { href: "/krs", label: "Pengisian KRS", icon: GraduationCap },
  { href: "/approvals", label: "Persetujuan KRS", icon: ClipboardCheck },
];

const upcomingModules = [
  { name: "Tagihan UKT", phase: "Fase 3", icon: CreditCard },
  { name: "Nilai & Transkrip", phase: "Fase 4", icon: FileCheck2 },
];

interface AppShellProps {
  title?: string;
  subtitle?: string;
  children: (session: AuthSession) => ReactNode;
}

export function AppShell({ title, subtitle, children }: AppShellProps) {
  const router = useRouter();
  const pathname = usePathname();
  const { session, hydrated, setSession, clearSession } = useAuth();
  const [switcherOpen, setSwitcherOpen] = useState(false);

  useEffect(() => {
    if (hydrated && !session) {
      router.replace("/login");
    }
  }, [hydrated, session, router]);

  const demoQuery = useQuery({
    queryKey: ["demo-accounts"],
    queryFn: fetchDemoAccounts,
    enabled: Boolean(session),
  });

  const switchMutation = useMutation({
    mutationFn: demoSwitch,
    onSuccess: (next) => {
      setSwitcherOpen(false);
      setSession(next);
    },
  });

  if (!hydrated || !session) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 text-sm text-slate-500">
        Memuat SiakadCore...
      </div>
    );
  }

  const theme = getCampusTheme(session.tenant.code);

  function handleLogout() {
    clearSession();
    router.replace("/login");
  }

  return (
    <div className="flex min-h-screen bg-slate-50">
      {/* Sidebar */}
      <aside className="hidden w-68 shrink-0 flex-col border-r border-slate-200 bg-white lg:flex">
        <div className="flex items-center gap-3 border-b border-slate-100 px-5 py-4">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-slate-900 text-white">
            <GraduationCap className="h-5 w-5" />
          </div>
          <div>
            <p className="text-sm font-bold text-slate-900">SiakadCore</p>
            <p className="text-[11px] text-slate-500">Fase 2 — KRS Engine</p>
          </div>
        </div>

        <div className="p-4">
          <div
            className={`rounded-xl border p-3.5 ${theme.border} ${theme.softBg}`}
          >
            <div className="flex items-center justify-between">
              <span className="text-[10px] font-bold uppercase tracking-wider text-slate-500">
                Kampus Aktif
              </span>
              <span className={`h-2 w-2 rounded-full ${theme.dot}`} />
            </div>
            <p className="mt-1 text-sm font-bold leading-snug text-slate-900">
              {session.tenant.name}
            </p>
            <code
              className={`mt-2 inline-block rounded border px-1.5 py-0.5 text-[11px] font-semibold ${theme.badge}`}
            >
              {session.tenant.code}
            </code>
          </div>
        </div>

        <nav className="flex-1 space-y-1 px-3">
          <p className="px-2 pb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
            Menu Utama
          </p>
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href;
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-semibold transition ${
                  active
                    ? `${theme.solidBg} text-white`
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                }`}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </Link>
            );
          })}

          <p className="px-2 pt-4 pb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
            Modul Berikutnya
          </p>
          {upcomingModules.map((mod) => {
            const Icon = mod.icon;
            return (
              <div
                key={mod.name}
                className="flex items-center justify-between rounded-lg px-3 py-2 text-sm text-slate-400"
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="h-4 w-4" />
                  {mod.name}
                </span>
                <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-500">
                  {mod.phase}
                </span>
              </div>
            );
          })}
        </nav>

        <div className="border-t border-slate-100 p-4">
          <p className="truncate text-sm font-semibold text-slate-900">
            {session.user.full_name}
          </p>
          <p className="truncate text-xs text-slate-500">
            {session.user.email}
          </p>
          <div className="mt-2 flex items-center justify-between">
            <span
              className={`rounded-md border px-2 py-0.5 text-[11px] font-semibold ${roleBadgeClass(
                session.user.role
              )}`}
            >
              {formatRole(session.user.role)}
            </span>
            <button
              type="button"
              onClick={handleLogout}
              className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900"
            >
              <LogOut className="h-3.5 w-3.5" />
              Keluar
            </button>
          </div>
        </div>
      </aside>

      {/* Main Content */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-white/95 px-4 py-3.5 backdrop-blur sm:px-6 lg:px-8">
          <div className="flex items-center gap-3">
            <div className="lg:hidden">
              <span
                className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold ${theme.badge}`}
              >
                <span className={`h-2 w-2 rounded-full ${theme.dot}`} />
                {theme.shortLabel}
              </span>
            </div>
            <div>
              <h1 className="text-base font-bold text-slate-900 sm:text-lg">
                {title || session.tenant.name}
              </h1>
              <p className="text-xs text-slate-500">
                {subtitle || (
                  <>
                    Tenant ID:{" "}
                    <code className="font-mono text-slate-700">
                      {session.tenant.id}
                    </code>
                  </>
                )}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <div className="relative">
              <button
                type="button"
                onClick={() => setSwitcherOpen((v) => !v)}
                className="inline-flex items-center gap-2 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 shadow-xs transition hover:bg-slate-50 sm:text-sm"
              >
                {switchMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <ArrowLeftRight className="h-4 w-4 text-slate-500" />
                )}
                Ganti Kampus / Peran
              </button>

              {switcherOpen && (
                <div className="absolute right-0 mt-2 w-80 max-w-[92vw] rounded-2xl border border-slate-200 bg-white p-3 shadow-xl sm:w-96">
                  <p className="px-2 pb-2 text-xs font-semibold text-slate-500">
                    One-Click Role Switcher
                  </p>
                  <div className="max-h-96 space-y-3 overflow-y-auto">
                    {demoQuery.data?.map((group) => {
                      const gTheme = getCampusTheme(group.tenant.code);
                      return (
                        <div
                          key={group.tenant.id}
                          className={`rounded-xl border p-2.5 ${gTheme.border} ${gTheme.softBg}`}
                        >
                          <div className="mb-1.5 flex items-center justify-between px-1">
                            <span className="text-xs font-bold text-slate-900">
                              {group.tenant.name}
                            </span>
                            <code className="text-[10px] font-semibold text-slate-600">
                              {group.tenant.code}
                            </code>
                          </div>
                          <div className="space-y-1">
                            {group.users.map((u) => {
                              const isCurrent = u.id === session.user.id;
                              return (
                                <button
                                  key={u.id}
                                  type="button"
                                  disabled={isCurrent || switchMutation.isPending}
                                  onClick={() =>
                                    switchMutation.mutate({
                                      tenant_code: group.tenant.code,
                                      email: u.email,
                                      role: u.role,
                                    })
                                  }
                                  className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs transition ${
                                    isCurrent
                                      ? "bg-slate-900 text-white"
                                      : "bg-white text-slate-800 hover:bg-slate-100"
                                  }`}
                                >
                                  <div className="min-w-0 pr-2">
                                    <p className="truncate font-semibold">
                                      {u.full_name}
                                    </p>
                                    <p
                                      className={`truncate text-[11px] ${
                                        isCurrent
                                          ? "text-slate-300"
                                          : "text-slate-500"
                                      }`}
                                    >
                                      {u.email}
                                    </p>
                                  </div>
                                  <span
                                    className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold ${
                                      isCurrent
                                        ? "bg-white/20 text-white"
                                        : "bg-slate-100 text-slate-700"
                                    }`}
                                  >
                                    {isCurrent ? "Aktif" : formatRole(u.role)}
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>

            <button
              type="button"
              onClick={handleLogout}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-600 transition hover:bg-slate-100 lg:hidden"
            >
              <LogOut className="h-4 w-4" />
              Keluar
            </button>
          </div>
        </header>

        {/* Mobile Nav Strip */}
        <nav className="flex gap-1 overflow-x-auto border-b border-slate-200 bg-white px-4 py-2 lg:hidden">
          {navItems.map((item) => {
            const active = pathname === item.href;
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`shrink-0 rounded-lg px-3 py-1.5 text-xs font-semibold ${
                  active
                    ? `${theme.solidBg} text-white`
                    : "text-slate-600 hover:bg-slate-100"
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        <main className="mx-auto w-full max-w-6xl flex-1 space-y-6 p-4 sm:p-6 lg:p-8">
          {children(session)}
        </main>
      </div>
    </div>
  );
}
