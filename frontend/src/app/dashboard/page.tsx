"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowLeftRight,
  BookOpen,
  Building2,
  Check,
  Copy,
  CreditCard,
  Database,
  FileCheck2,
  GraduationCap,
  KeyRound,
  LayoutDashboard,
  Loader2,
  LogOut,
  ShieldCheck,
  Users,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import {
  ApiError,
  demoSwitch,
  fetchCurrentTenant,
  fetchDemoAccounts,
  fetchTenantUsers,
} from "@/lib/api";
import { formatRole, getCampusTheme, roleBadgeClass } from "@/lib/theme";

const upcomingModules = [
  { name: "Kurikulum & DAG", phase: "Fase 2", icon: BookOpen },
  { name: "Mesin KRS", phase: "Fase 2", icon: GraduationCap },
  { name: "Tagihan UKT", phase: "Fase 3", icon: CreditCard },
  { name: "Nilai & Transkrip", phase: "Fase 4", icon: FileCheck2 },
];

export default function DashboardPage() {
  const router = useRouter();
  const { session, hydrated, setSession, clearSession } = useAuth();
  const [switcherOpen, setSwitcherOpen] = useState(false);
  const [copiedKey, setCopiedKey] = useState(false);

  useEffect(() => {
    if (hydrated && !session) {
      router.replace("/login");
    }
  }, [hydrated, session, router]);

  const tenantQuery = useQuery({
    queryKey: ["tenant-current", session?.tenant.id],
    queryFn: () => fetchCurrentTenant(session!),
    enabled: Boolean(session),
  });

  const usersQuery = useQuery({
    queryKey: ["tenant-users", session?.tenant.id],
    queryFn: () => fetchTenantUsers(session!),
    enabled: Boolean(session),
  });

  const demoQuery = useQuery({
    queryKey: ["demo-accounts"],
    queryFn: fetchDemoAccounts,
    enabled: Boolean(session),
  });

  useEffect(() => {
    const err = tenantQuery.error || usersQuery.error;
    if (err instanceof ApiError && err.status === 401) {
      clearSession();
      router.replace("/login");
    }
  }, [tenantQuery.error, usersQuery.error, clearSession, router]);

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
        Memuat dasbor...
      </div>
    );
  }

  const theme = getCampusTheme(session.tenant.code);

  function handleLogout() {
    clearSession();
    router.replace("/login");
  }

  function handleCopyPublicKey() {
    if (!tenantQuery.data?.public_key_ed25519) return;
    navigator.clipboard.writeText(tenantQuery.data.public_key_ed25519);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 1800);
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
            <p className="text-[11px] text-slate-500">Fase 1 — Multi-Tenant</p>
          </div>
        </div>

        {/* Active Campus Card */}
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

        {/* Navigation */}
        <nav className="flex-1 space-y-1 px-3">
          <p className="px-2 pb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
            Menu Utama
          </p>
          <div
            className={`flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-semibold text-white ${theme.solidBg}`}
          >
            <LayoutDashboard className="h-4 w-4" />
            Dasbor &amp; Isolasi RLS
          </div>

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

        {/* User Footer */}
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
        {/* Top Bar */}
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
                {session.tenant.name}
              </h1>
              <p className="text-xs text-slate-500">
                Tenant ID:{" "}
                <code className="font-mono text-slate-700">
                  {session.tenant.id}
                </code>
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {/* Quick Role Switcher */}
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

        {/* Body */}
        <main className="mx-auto w-full max-w-6xl flex-1 space-y-6 p-4 sm:p-6 lg:p-8">
          {/* KPI Strip */}
          <section className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
              <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
                <span>Kode Tenant</span>
                <Building2 className={`h-4 w-4 ${theme.accentText}`} />
              </div>
              <p className="mt-2 text-xl font-bold text-slate-900">
                {session.tenant.code}
              </p>
              <p className="mt-1 text-xs text-slate-500">
                Header{" "}
                <code className="rounded bg-slate-100 px-1 py-0.5">
                  X-Tenant-Code
                </code>{" "}
                cocok
              </p>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
              <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
                <span>Peran Aktif</span>
                <ShieldCheck className="h-4 w-4 text-violet-600" />
              </div>
              <p className="mt-2 text-xl font-bold text-slate-900">
                {formatRole(session.user.role)}
              </p>
              <p className="mt-1 truncate text-xs text-slate-500">
                {session.user.full_name}
              </p>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
              <div className="flex items-center justify-between text-xs font-semibold text-slate-500">
                <span>Pengguna Terlihat</span>
                <Users className="h-4 w-4 text-sky-600" />
              </div>
              <p className="mt-2 text-xl font-bold text-slate-900">
                {usersQuery.isLoading ? "..." : usersQuery.data?.meta.count ?? 0}
              </p>
              <p className="mt-1 text-xs text-slate-500">
                Hanya baris milik {theme.shortLabel}
              </p>
            </div>

            <div className="rounded-2xl border border-emerald-200 bg-emerald-50/70 p-5 shadow-xs">
              <div className="flex items-center justify-between text-xs font-semibold text-emerald-800">
                <span>Isolasi Database</span>
                <Database className="h-4 w-4 text-emerald-600" />
              </div>
              <p className="mt-2 text-xl font-bold text-emerald-950">
                FORCE RLS
              </p>
              <p className="mt-1 text-xs text-emerald-700">
                Scoped via{" "}
                <code className="rounded bg-emerald-100 px-1 py-0.5">
                  set_config(..., true)
                </code>
              </p>
            </div>
          </section>

          {/* Isolated Users Table */}
          <section className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-xs">
            <div className="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 px-5 py-4 sm:px-6">
              <div>
                <h2 className="text-base font-bold text-slate-900">
                  Direktori Pengguna ({theme.shortLabel})
                </h2>
                <p className="mt-1 text-xs text-slate-500">
                  {usersQuery.data?.meta.query_note ||
                    "Backend menjalankan SELECT ... FROM users tanpa klausa WHERE tenant_id."}
                </p>
              </div>
              <span
                className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold ${theme.badge}`}
              >
                <ShieldCheck className="h-3.5 w-3.5" />
                {usersQuery.data?.meta.isolation_layer ||
                  "postgresql_force_rls_set_local"}
              </span>
            </div>

            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
                <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                  <tr>
                    <th className="px-5 py-3 sm:px-6">Nama</th>
                    <th className="px-5 py-3">Email</th>
                    <th className="px-5 py-3">Peran</th>
                    <th className="px-5 py-3">Tenant ID (RLS Proof)</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {usersQuery.isLoading && (
                    <tr>
                      <td
                        colSpan={4}
                        className="px-6 py-8 text-center text-sm text-slate-500"
                      >
                        <Loader2 className="mr-2 inline h-4 w-4 animate-spin" />
                        Memuat data terisolasi...
                      </td>
                    </tr>
                  )}
                  {usersQuery.data?.data.map((u) => {
                    const isSelf = u.id === session.user.id;
                    return (
                      <tr
                        key={u.id}
                        className={isSelf ? "bg-slate-50/80" : "bg-white"}
                      >
                        <td className="px-5 py-3.5 font-semibold text-slate-900 sm:px-6">
                          {u.full_name}
                          {isSelf && (
                            <span className="ml-2 rounded bg-slate-900 px-1.5 py-0.5 text-[10px] font-semibold text-white">
                              Anda
                            </span>
                          )}
                        </td>
                        <td className="px-5 py-3.5 text-slate-600">{u.email}</td>
                        <td className="px-5 py-3.5">
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-xs font-semibold ${roleBadgeClass(
                              u.role
                            )}`}
                          >
                            {formatRole(u.role)}
                          </span>
                        </td>
                        <td className="px-5 py-3.5 font-mono text-xs text-slate-600">
                          {u.tenant_id}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>

          {/* Tenant Cryptographic Identity */}
          <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs sm:p-6">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <KeyRound className={`h-5 w-5 ${theme.accentText}`} />
                <h2 className="text-base font-bold text-slate-900">
                  Identitas Kriptografi Tenant (Ed25519)
                </h2>
              </div>
              <span className="rounded-full bg-slate-100 px-2.5 py-1 text-[11px] font-semibold text-slate-600">
                Siap untuk Transkrip QR Fase 4
              </span>
            </div>
            <p className="mt-1 text-xs text-slate-500">
              Setiap kampus memiliki pasangan kunci Ed25519 unik. Kunci privat
              disimpan terenkripsi AES-256-GCM dan tidak pernah dikirim ke
              klien.
            </p>

            <div className="mt-4 flex flex-col gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0">
                <p className="text-[10px] font-bold uppercase tracking-wider text-slate-500">
                  Public Key (Base64)
                </p>
                <p className="mt-1 truncate font-mono text-xs text-slate-800">
                  {tenantQuery.data?.public_key_ed25519 || "Memuat..."}
                </p>
              </div>
              <button
                type="button"
                onClick={handleCopyPublicKey}
                className="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-100"
              >
                {copiedKey ? (
                  <>
                    <Check className="h-3.5 w-3.5 text-emerald-600" />
                    Tersalin
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" />
                    Salin
                  </>
                )}
              </button>
            </div>
          </section>
        </main>
      </div>
    </div>
  );
}
