"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Building2,
  Check,
  Copy,
  Database,
  KeyRound,
  Loader2,
  ShieldCheck,
  Users,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import { useAuth } from "@/components/auth-provider";
import { ApiError, fetchCurrentTenant, fetchTenantUsers } from "@/lib/api";
import { formatRole, getCampusTheme, roleBadgeClass } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

function DashboardContent({ session }: { session: AuthSession }) {
  const router = useRouter();
  const { clearSession } = useAuth();
  const [copiedKey, setCopiedKey] = useState(false);

  const tenantQuery = useQuery({
    queryKey: ["tenant-current", session.tenant.id],
    queryFn: () => fetchCurrentTenant(session),
  });

  const usersQuery = useQuery({
    queryKey: ["tenant-users", session.tenant.id],
    queryFn: () => fetchTenantUsers(session),
  });

  useEffect(() => {
    const err = tenantQuery.error || usersQuery.error;
    if (err instanceof ApiError && err.status === 401) {
      clearSession();
      router.replace("/login");
    }
  }, [tenantQuery.error, usersQuery.error, clearSession, router]);

  const theme = getCampusTheme(session.tenant.code);

  function handleCopyPublicKey() {
    if (!tenantQuery.data?.public_key_ed25519) return;
    navigator.clipboard?.writeText(tenantQuery.data.public_key_ed25519);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 1800);
  }

  return (
    <>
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
            {usersQuery.data?.meta.total_count &&
            usersQuery.data.meta.total_count > usersQuery.data.meta.count
              ? `Total DB: ${usersQuery.data.meta.total_count} (termasuk loadtest)`
              : `Hanya baris milik ${theme.shortLabel}`}
          </p>
        </div>

        <div className="rounded-2xl border border-emerald-200 bg-emerald-50/70 p-5 shadow-xs">
          <div className="flex items-center justify-between text-xs font-semibold text-emerald-800">
            <span>Isolasi Database</span>
            <Database className="h-4 w-4 text-emerald-600" />
          </div>
          <p className="mt-2 text-xl font-bold text-emerald-950">FORCE RLS</p>
          <p className="mt-1 text-xs text-emerald-700">
            Scoped via{" "}
            <code className="rounded bg-emerald-100 px-1 py-0.5">
              set_config(..., true)
            </code>
          </p>
        </div>
      </section>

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
          disimpan terenkripsi AES-256-GCM dan tidak pernah dikirim ke klien.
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
    </>
  );
}

export default function DashboardPage() {
  return <AppShell>{(session) => <DashboardContent session={session} />}</AppShell>;
}
