"use client";

import { useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowLeftRight,
  Award,
  BookOpen,
  CalendarDays,
  Check,
  ClipboardCheck,
  CreditCard,
  FileCheck2,
  GraduationCap,
  LayoutDashboard,
  Loader2,
  LogOut,
  QrCode,
  ShieldCheck,
  X,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import { Avatar } from "@/components/ui";
import { demoSwitch, fetchAcademicTerms, fetchDemoAccounts } from "@/lib/api";
import {
  formatRole,
  getCampusTheme,
  roleDescription,
} from "@/lib/theme";
import type { AuthSession, UserRole } from "@/lib/types";

interface NavItem {
  href: string;
  label: string;
  icon: typeof LayoutDashboard;
  primaryRoles: UserRole[];
}

const navItems: NavItem[] = [
  {
    href: "/dashboard",
    label: "Beranda",
    icon: LayoutDashboard,
    primaryRoles: ["admin_kampus", "super_admin"],
  },
  {
    href: "/krs",
    label: "Pengisian KRS",
    icon: GraduationCap,
    primaryRoles: ["mahasiswa"],
  },
  {
    href: "/approvals",
    label: "Persetujuan KRS",
    icon: ClipboardCheck,
    primaryRoles: ["dosen"],
  },
  {
    href: "/curriculum",
    label: "Kurikulum & Prasyarat",
    icon: BookOpen,
    primaryRoles: ["admin_prodi", "admin_kampus"],
  },
  {
    href: "/billing",
    label: "Tagihan UKT",
    icon: CreditCard,
    primaryRoles: ["mahasiswa", "admin_kampus"],
  },
  {
    href: "/grades",
    label: "Penilaian & Audit",
    icon: Award,
    primaryRoles: ["dosen", "admin_prodi", "admin_kampus"],
  },
  {
    href: "/transcripts",
    label: "Transkrip QR Ed25519",
    icon: FileCheck2,
    primaryRoles: ["mahasiswa", "admin_kampus"],
  },
];

interface AppShellProps {
  title?: string;
  subtitle?: string;
  headerAction?: ReactNode;
  children: (session: AuthSession) => ReactNode;
}

export function AppShell({
  title,
  subtitle,
  headerAction,
  children,
}: AppShellProps) {
  const router = useRouter();
  const pathname = usePathname();
  const { session, hydrated, setSession, clearSession } = useAuth();
  const [switcherOpen, setSwitcherOpen] = useState(false);

  useEffect(() => {
    if (hydrated && !session) {
      router.replace("/login");
    }
  }, [hydrated, session, router]);

  useEffect(() => {
    if (!switcherOpen) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") setSwitcherOpen(false);
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [switcherOpen]);

  const demoQuery = useQuery({
    queryKey: ["demo-accounts"],
    queryFn: fetchDemoAccounts,
    enabled: Boolean(session),
  });

  const termsQuery = useQuery({
    queryKey: ["terms", session?.tenant.id],
    queryFn: () => fetchAcademicTerms(session!),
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
      <div className="flex min-h-screen items-center justify-center bg-[#f4f6fa]">
        <div className="flex items-center gap-3 rounded-2xl border border-slate-200 bg-white px-5 py-3.5 text-sm font-medium text-slate-600 shadow-xs">
          <Loader2 className="h-4 w-4 animate-spin text-indigo-600" />
          Memuat portal akademik...
        </div>
      </div>
    );
  }

  const theme = getCampusTheme(session.tenant.code);
  const activeTerm =
    termsQuery.data?.find((t) => t.is_active) || termsQuery.data?.[0];

  function handleLogout() {
    clearSession();
    router.replace("/login");
  }

  return (
    <div className="flex min-h-screen bg-[#f4f6fa]">
      {/* Institutional Dark Sidebar */}
      <aside
        className={`hidden w-72 shrink-0 flex-col border-r text-white lg:flex ${theme.sidebarBg} ${theme.sidebarBorder}`}
      >
        <div className="flex items-center gap-3 border-b border-white/10 px-6 py-5">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white/12 text-white ring-1 ring-white/15">
            <GraduationCap className="h-5 w-5" />
          </div>
          <div className="min-w-0">
            <p className="text-base font-bold tracking-tight text-white">
              SiakadCore
            </p>
            <p className={`truncate text-xs ${theme.sidebarMuted}`}>
              Portal Akademik Terpadu
            </p>
          </div>
        </div>

        {/* Active Campus Card */}
        <div className="px-4 pt-5 pb-3">
          <div className="rounded-2xl border border-white/10 bg-white/[0.05] p-4">
            <div className="flex items-center justify-between gap-2">
              <span
                className={`text-[10px] font-bold uppercase tracking-widest ${theme.sidebarMuted}`}
              >
                Institusi Aktif
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-400/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                RLS Aktif
              </span>
            </div>
            <p className="mt-2 text-sm font-bold leading-snug text-white">
              {session.tenant.name}
            </p>
            <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
              <span className="rounded-md bg-white/10 px-2 py-0.5 font-mono text-[11px] font-medium text-white/90">
                {session.tenant.code}
              </span>
              {activeTerm && (
                <span className="rounded-md bg-white/8 px-2 py-0.5 text-[11px] text-white/75">
                  {activeTerm.code}
                </span>
              )}
            </div>
          </div>
        </div>

        {/* Navigation */}
        <nav aria-label="Menu Utama" className="flex-1 space-y-1 px-3 py-2">
          <p
            className={`px-3 pb-1.5 text-[10px] font-bold uppercase tracking-widest ${theme.sidebarMuted}`}
          >
            Menu Akademik
          </p>
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href;
            const isPrimaryForRole = item.primaryRoles.includes(
              session.user.role
            );
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`group flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium transition duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/40 ${
                  active
                    ? `${theme.sidebarActive} font-semibold`
                    : `text-slate-300 ${theme.sidebarHover}`
                }`}
              >
                <span className="flex items-center gap-3">
                  <Icon
                    className={`h-4 w-4 transition ${
                      active
                        ? "text-white"
                        : "text-slate-400 group-hover:text-white"
                    }`}
                  />
                  {item.label}
                </span>
                {isPrimaryForRole && !active && (
                  <span className="h-1.5 w-1.5 rounded-full bg-white/45" />
                )}
              </Link>
            );
          })}

          <div className="pt-5">
            <p
              className={`px-3 pb-1.5 text-[10px] font-bold uppercase tracking-widest ${theme.sidebarMuted}`}
            >
              Portal Publik
            </p>
            <Link
              href="/verify"
              className={`group flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium text-slate-300 transition duration-150 ${theme.sidebarHover}`}
            >
              <span className="flex items-center gap-3">
                <QrCode className="h-4 w-4 text-slate-400 group-hover:text-white" />
                Verifikasi Transkrip
              </span>
              <span className="rounded-md bg-emerald-400/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-300">
                Publik
              </span>
            </Link>
          </div>
        </nav>

        {/* User Profile Footer */}
        <div className="border-t border-white/10 p-4">
          <div className="flex items-center gap-3 rounded-xl bg-white/[0.05] p-3">
            <Avatar
              name={session.user.full_name}
              role={session.user.role}
              size="md"
            />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold text-white">
                {session.user.full_name}
              </p>
              <p className="truncate text-[11px] text-slate-300/80">
                {formatRole(session.user.role)}
                {session.user.nim ? ` · ${session.user.nim}` : ""}
              </p>
            </div>
            <button
              type="button"
              onClick={handleLogout}
              title="Keluar"
              aria-label="Keluar dari sesi"
              className="cursor-pointer rounded-lg p-2 text-slate-300 transition hover:bg-white/10 hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/40"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Column */}
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Top Bar */}
        <header className="sticky top-0 z-30 border-b border-slate-200/80 bg-white/90 backdrop-blur-md">
          <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-6 lg:px-8">
            <div className="flex min-w-0 items-center gap-3">
              <div className="lg:hidden">
                <span
                  className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold ${theme.badge}`}
                >
                  <span className={`h-2 w-2 rounded-full ${theme.dot}`} />
                  {theme.shortLabel}
                </span>
              </div>
              <div className="min-w-0">
                <h1 className="truncate text-lg font-bold tracking-tight text-slate-900 sm:text-xl">
                  {title || "Beranda Akademik"}
                </h1>
                {subtitle && (
                  <p className="truncate text-xs text-slate-500">{subtitle}</p>
                )}
              </div>
            </div>

            <div className="flex items-center gap-2.5">
              {activeTerm && (
                <div className="hidden items-center gap-1.5 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-slate-700 md:inline-flex">
                  <CalendarDays className="h-3.5 w-3.5 text-slate-500" />
                  {activeTerm.name}
                </div>
              )}

              {headerAction}

              <button
                type="button"
                onClick={() => setSwitcherOpen(true)}
                className={`inline-flex cursor-pointer items-center gap-2 rounded-xl border border-slate-300/90 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 shadow-2xs transition hover:border-slate-400 hover:bg-slate-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-1 sm:text-sm ${theme.ring}`}
              >
                {switchMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin text-slate-500" />
                ) : (
                  <ArrowLeftRight className="h-4 w-4 text-slate-500" />
                )}
                <span>Ganti Peran</span>
                <span
                  className={`hidden rounded-md border px-1.5 py-0.5 text-[10px] font-bold sm:inline ${theme.badge}`}
                >
                  {theme.shortLabel}
                </span>
              </button>

              <button
                type="button"
                onClick={handleLogout}
                aria-label="Keluar"
                className="inline-flex cursor-pointer items-center justify-center rounded-xl border border-slate-200 bg-white p-2 text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 lg:hidden"
              >
                <LogOut className="h-4 w-4" />
              </button>
            </div>
          </div>

          {/* Mobile Nav Strip */}
          <nav
            aria-label="Navigasi Mobile"
            className="flex gap-1.5 overflow-x-auto border-t border-slate-100 bg-white px-4 py-2 lg:hidden"
          >
            {navItems.map((item) => {
              const Icon = item.icon;
              const active = pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition ${
                    active
                      ? `${theme.solidBg} text-white`
                      : "text-slate-600 hover:bg-slate-100"
                  }`}
                >
                  <Icon className="h-3.5 w-3.5" />
                  {item.label}
                </Link>
              );
            })}
          </nav>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 space-y-6 px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
          {children(session)}
        </main>
      </div>

      {/* Centered Accessible Role & Campus Switcher Modal */}
      {switcherOpen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="switcher-dialog-title"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4 backdrop-blur-xs"
          onClick={() => setSwitcherOpen(false)}
        >
          <div
            className="w-full max-w-3xl overflow-hidden rounded-3xl border border-slate-200 bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-slate-100 px-6 py-4">
              <div>
                <h2
                  id="switcher-dialog-title"
                  className="text-base font-bold text-slate-900"
                >
                  Ganti Kampus atau Peran Demo
                </h2>
                <p className="mt-0.5 text-xs text-slate-500">
                  Berpindah instan antar-institusi untuk merasakan alur tiap peran
                  dan isolasi data PostgreSQL RLS.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setSwitcherOpen(false)}
                aria-label="Tutup dialog"
                className="cursor-pointer rounded-xl p-2 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="max-h-[75vh] overflow-y-auto p-6">
              {demoQuery.isLoading ? (
                <div className="flex items-center justify-center gap-2 py-12 text-sm text-slate-500">
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Memuat daftar akun demo...
                </div>
              ) : (
                <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                  {demoQuery.data?.map((group) => {
                    const gTheme = getCampusTheme(group.tenant.code);
                    return (
                      <div
                        key={group.tenant.id}
                        className={`rounded-2xl border p-4 ${gTheme.border} ${gTheme.softBg}`}
                      >
                        <div className="mb-3 flex items-center justify-between gap-2 px-1">
                          <div className="flex items-center gap-2">
                            <span
                              className={`h-2.5 w-2.5 rounded-full ${gTheme.dot}`}
                            />
                            <h3 className="text-sm font-bold text-slate-900">
                              {group.tenant.name}
                            </h3>
                          </div>
                          <span
                            className={`shrink-0 whitespace-nowrap rounded-md border px-2 py-0.5 font-mono text-[10px] font-bold ${gTheme.badge}`}
                          >
                            {group.tenant.code}
                          </span>
                        </div>

                        <div className="space-y-2">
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
                                className={`flex w-full cursor-pointer items-center gap-3 rounded-xl border p-3 text-left transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-900 disabled:cursor-default ${
                                  isCurrent
                                    ? "border-slate-900 bg-slate-900 text-white shadow-sm"
                                    : "border-white bg-white text-slate-900 shadow-2xs hover:border-slate-300 hover:shadow-xs"
                                }`}
                              >
                                <Avatar
                                  name={u.full_name}
                                  role={u.role}
                                  size="sm"
                                />
                                <div className="min-w-0 flex-1">
                                  <div className="flex items-center justify-between gap-2">
                                    <p className="truncate text-xs font-bold">
                                      {u.full_name}
                                    </p>
                                    <span
                                      className={`shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-semibold ${
                                        isCurrent
                                          ? "bg-white/15 text-white"
                                          : "bg-slate-100 text-slate-600"
                                      }`}
                                    >
                                      {formatRole(u.role)}
                                    </span>
                                  </div>
                                  <p
                                    className={`mt-0.5 truncate text-[11px] ${
                                      isCurrent
                                        ? "text-slate-300"
                                        : "text-slate-500"
                                    }`}
                                  >
                                    {roleDescription(u.role)}
                                  </p>
                                </div>
                                {isCurrent && (
                                  <Check className="h-4 w-4 shrink-0 text-emerald-400" />
                                )}
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            <div className="flex items-center justify-between border-t border-slate-100 bg-slate-50/70 px-6 py-3 text-xs text-slate-500">
              <span className="inline-flex items-center gap-1.5">
                <ShieldCheck className="h-4 w-4 text-emerald-600" />
                Cache kueri dibersihkan otomatis setiap kali pindah kampus
              </span>
              <span className="hidden font-mono text-[11px] sm:inline">
                Tekan ESC untuk menutup
              </span>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
