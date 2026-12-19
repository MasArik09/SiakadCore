"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  BookOpen,
  Building2,
  Check,
  ChevronDown,
  ClipboardCheck,
  Copy,
  Database,
  GraduationCap,
  KeyRound,
  Search,
  ShieldCheck,
  Users,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import { useAuth } from "@/components/auth-provider";
import { Avatar, StatCard, TableSkeleton } from "@/components/ui";
import { ApiError, fetchCurrentTenant, fetchTenantUsers } from "@/lib/api";
import {
  formatRole,
  getCampusTheme,
  roleBadgeClass,
  roleDescription,
} from "@/lib/theme";
import type { AuthSession, UserRole } from "@/lib/types";

function getPrimaryAction(role: UserRole): {
  href: string;
  label: string;
  desc: string;
  icon: typeof GraduationCap;
} {
  switch (role) {
    case "mahasiswa":
      return {
        href: "/krs",
        label: "Mulai Pengisian KRS",
        desc: "Pilih kelas terbuka, cek prasyarat, dan susun jadwal mingguan.",
        icon: GraduationCap,
      };
    case "dosen":
      return {
        href: "/approvals",
        label: "Tinjau Pengajuan KRS",
        desc: "Setujui atau batalkan KRS mahasiswa bimbingan akademik Anda.",
        icon: ClipboardCheck,
      };
    default:
      return {
        href: "/curriculum",
        label: "Kelola Kurikulum & DAG",
        desc: "Susun struktur mata kuliah dan validasi graf prasyarat.",
        icon: BookOpen,
      };
  }
}

function DashboardContent({ session }: { session: AuthSession }) {
  const router = useRouter();
  const { clearSession } = useAuth();
  const [copiedKey, setCopiedKey] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [roleFilter, setRoleFilter] = useState<string>("all");
  const [inspectorOpen, setInspectorOpen] = useState(false);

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
  const primaryAction = getPrimaryAction(session.user.role);
  const PrimaryIcon = primaryAction.icon;

  const filteredUsers = useMemo(() => {
    const list = usersQuery.data?.data || [];
    const q = searchQuery.trim().toLowerCase();
    return list.filter((u) => {
      if (roleFilter === "admin") {
        if (
          u.role !== "admin_kampus" &&
          u.role !== "admin_prodi" &&
          u.role !== "super_admin"
        ) {
          return false;
        }
      } else if (roleFilter !== "all" && u.role !== roleFilter) {
        return false;
      }
      if (!q) return true;
      return (
        u.full_name.toLowerCase().includes(q) ||
        u.email.toLowerCase().includes(q) ||
        (u.nim || "").toLowerCase().includes(q)
      );
    });
  }, [usersQuery.data, searchQuery, roleFilter]);

  function handleCopyPublicKey() {
    if (!tenantQuery.data?.public_key_ed25519) return;
    navigator.clipboard?.writeText(tenantQuery.data.public_key_ed25519);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 1800);
  }

  return (
    <>
      {/* Role-Aware Welcome Hero */}
      <section
        className={`relative overflow-hidden rounded-3xl bg-gradient-to-br p-6 text-white shadow-lg shadow-slate-900/10 sm:p-8 ${theme.heroGradient}`}
      >
        <div className="bg-academic-grid pointer-events-none absolute inset-0 opacity-50" />
        <div className="relative z-10 flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex items-start gap-4">
            <Avatar
              name={session.user.full_name}
              role={session.user.role}
              size="lg"
            />
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <span className="rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] font-semibold text-white">
                  {formatRole(session.user.role)}
                </span>
                {session.user.nim && (
                  <span className="rounded-full bg-white/10 px-2.5 py-0.5 font-mono text-[11px] text-white/90">
                    NIM {session.user.nim}
                  </span>
                )}
                {session.user.last_ips != null && (
                  <span className="rounded-full bg-emerald-400/20 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-200 tabular-nums">
                    IPS {session.user.last_ips.toFixed(2)}
                  </span>
                )}
              </div>
              <h2 className="mt-2 text-2xl font-extrabold tracking-tight text-white">
                Selamat datang, {session.user.full_name}
              </h2>
              <p className="mt-1 max-w-xl text-sm text-white/75">
                {session.tenant.name} — {roleDescription(session.user.role)}.
              </p>
            </div>
          </div>

          <Link
            href={primaryAction.href}
            className="group inline-flex shrink-0 items-center justify-between gap-4 rounded-2xl border border-white/15 bg-white/10 px-5 py-3.5 text-left backdrop-blur-xs transition hover:bg-white/18 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/60"
          >
            <div className="flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white text-slate-900 shadow-xs">
                <PrimaryIcon className="h-5 w-5" />
              </div>
              <div>
                <p className="text-sm font-bold text-white">
                  {primaryAction.label}
                </p>
                <p className="text-xs text-white/75">{primaryAction.desc}</p>
              </div>
            </div>
            <ArrowRight className="h-4 w-4 shrink-0 text-white/70 transition group-hover:translate-x-1 group-hover:text-white" />
          </Link>
        </div>
      </section>

      {/* KPI Cards */}
      <section className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Institusi Kampus"
          value={theme.shortLabel}
          hint={
            <span className="font-mono text-[11px] text-slate-500">
              {session.tenant.code}
            </span>
          }
          icon={<Building2 className={`h-4 w-4 ${theme.accentText}`} />}
        />

        <StatCard
          label="Hak Akses Aktif"
          value={formatRole(session.user.role)}
          hint={
            <span className="truncate block">{session.user.email}</span>
          }
          icon={<ShieldCheck className="h-4 w-4 text-violet-600" />}
        />

        <StatCard
          label="Pengguna Kampus"
          value={usersQuery.isLoading ? "—" : usersQuery.data?.meta.count ?? 0}
          hint={
            usersQuery.data?.meta.total_count &&
            usersQuery.data.meta.total_count > usersQuery.data.meta.count
              ? `Total DB: ${usersQuery.data.meta.total_count} (termasuk akun uji beban)`
              : `Terisolasi khusus ${theme.shortLabel}`
          }
          icon={<Users className="h-4 w-4 text-sky-600" />}
        />

        <StatCard
          label="Isolasi Multi-Tenant"
          value="RLS Aktif"
          hint="PostgreSQL FORCE RLS pada setiap transaksi"
          tone="emerald"
          icon={<Database className="h-4 w-4 text-emerald-600" />}
        />
      </section>

      {/* Directory Table */}
      <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
        <div className="flex flex-col gap-4 border-b border-slate-100 px-6 py-5 md:flex-row md:items-center md:justify-between">
          <div>
            <h2 className="text-base font-bold text-slate-900">
              Direktori Civitas Akademika
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Menampilkan akun terdaftar pada{" "}
              <strong className="font-semibold text-slate-700">
                {session.tenant.name}
              </strong>
              . Data kampus lain terisolasi otomatis oleh mesin basis data.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <div className="relative flex-1 sm:w-64 sm:flex-none">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Cari nama, email, atau NIM..."
                aria-label="Cari pengguna"
                className="w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pr-3 pl-9 text-xs text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15"
              />
            </div>

            <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50/80 p-0.5">
              {[
                { key: "all", label: "Semua" },
                { key: "admin", label: "Admin" },
                { key: "dosen", label: "Dosen" },
                { key: "mahasiswa", label: "Mahasiswa" },
              ].map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => setRoleFilter(tab.key)}
                  className={`cursor-pointer rounded-lg px-2.5 py-1.5 text-xs font-semibold transition ${
                    roleFilter === tab.key
                      ? "bg-white text-slate-900 shadow-2xs"
                      : "text-slate-500 hover:text-slate-800"
                  }`}
                >
                  {tab.label}
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
            <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-6 py-3.5">Pengguna</th>
                <th className="px-5 py-3.5">Peran</th>
                <th className="px-5 py-3.5">Identitas Akademik</th>
                <th className="px-6 py-3.5 text-right">Status Isolasi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {usersQuery.isLoading && <TableSkeleton rows={4} cols={4} />}

              {!usersQuery.isLoading && filteredUsers.length === 0 && (
                <tr>
                  <td colSpan={4} className="px-6 py-12 text-center">
                    <p className="text-sm font-semibold text-slate-700">
                      Tidak ada pengguna yang cocok
                    </p>
                    <p className="mt-1 text-xs text-slate-500">
                      Coba ubah kata kunci pencarian atau pilih filter peran
                      lainnya.
                    </p>
                  </td>
                </tr>
              )}

              {filteredUsers.map((u) => {
                const isSelf = u.id === session.user.id;
                return (
                  <tr
                    key={u.id}
                    className={`transition hover:bg-slate-50/70 ${
                      isSelf ? "bg-indigo-50/30" : "bg-white"
                    }`}
                  >
                    <td className="px-6 py-4">
                      <div className="flex items-center gap-3">
                        <Avatar name={u.full_name} role={u.role} size="sm" />
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <p className="truncate font-semibold text-slate-900">
                              {u.full_name}
                            </p>
                            {isSelf && (
                              <span className="rounded-md bg-slate-900 px-1.5 py-0.5 text-[10px] font-bold text-white">
                                Anda
                              </span>
                            )}
                          </div>
                          <p className="truncate text-xs text-slate-500">
                            {u.email}
                          </p>
                        </div>
                      </div>
                    </td>
                    <td className="px-5 py-4">
                      <span
                        className={`inline-flex rounded-full border px-2.5 py-0.5 text-xs font-semibold ${roleBadgeClass(
                          u.role
                        )}`}
                      >
                        {formatRole(u.role)}
                      </span>
                    </td>
                    <td className="px-5 py-4 text-xs text-slate-600">
                      {u.nim ? (
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="rounded-md bg-slate-100 px-2 py-0.5 font-mono font-semibold text-slate-800">
                            {u.nim}
                          </span>
                          {u.last_ips != null && (
                            <span className="text-slate-500 tabular-nums">
                              IPS {u.last_ips.toFixed(2)}
                            </span>
                          )}
                        </div>
                      ) : (
                        <span className="text-slate-400">
                          Staf / Pengajar {theme.shortLabel}
                        </span>
                      )}
                    </td>
                    <td className="px-6 py-4 text-right">
                      <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-700">
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        {theme.shortLabel}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      {/* Progressive Disclosure: Technical Architecture & Ed25519 Inspector */}
      <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
        <button
          type="button"
          onClick={() => setInspectorOpen((v) => !v)}
          aria-expanded={inspectorOpen}
          className="flex w-full cursor-pointer items-center justify-between gap-4 px-6 py-4 text-left transition hover:bg-slate-50/80"
        >
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-slate-100 text-slate-700">
              <KeyRound className={`h-5 w-5 ${theme.accentText}`} />
            </div>
            <div>
              <h2 className="text-sm font-bold text-slate-900">
                Inspektor Keamanan Tenant &amp; Kunci Kriptografi Ed25519
              </h2>
              <p className="text-xs text-slate-500">
                Lihat bukti teknis isolasi PostgreSQL FORCE RLS, Tenant UUID,
                dan Public Key penandatangan transkrip.
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <span className="hidden rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700 sm:inline">
              Verified RLS + Ed25519
            </span>
            <ChevronDown
              className={`h-5 w-5 text-slate-400 transition duration-200 ${
                inspectorOpen ? "rotate-180 text-slate-700" : ""
              }`}
            />
          </div>
        </button>

        {inspectorOpen && (
          <div className="grid grid-cols-1 gap-4 border-t border-slate-100 bg-slate-50/50 p-6 lg:grid-cols-2">
            <div className="rounded-2xl border border-slate-200 bg-white p-4">
              <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400">
                Konteks Transaksi PostgreSQL RLS
              </p>
              <dl className="mt-3 space-y-2.5 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-slate-500">Tenant UUID</dt>
                  <dd className="font-mono font-medium text-slate-800">
                    {session.tenant.id}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-slate-500">Lapisan Isolasi</dt>
                  <dd className="rounded-md bg-emerald-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-emerald-700">
                    {usersQuery.data?.meta.isolation_layer ||
                      "postgresql_force_rls_set_local"}
                  </dd>
                </div>
                <div className="pt-1 text-slate-500">
                  {usersQuery.data?.meta.query_note ||
                    "Backend menjalankan SELECT ... FROM users tanpa klausa WHERE tenant_id."}
                </div>
              </dl>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-4">
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400">
                  Ed25519 Public Key (Base64)
                </p>
                <button
                  type="button"
                  onClick={handleCopyPublicKey}
                  className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-[11px] font-semibold text-slate-700 transition hover:bg-slate-100"
                >
                  {copiedKey ? (
                    <>
                      <Check className="h-3.5 w-3.5 text-emerald-600" />
                      Tersalin
                    </>
                  ) : (
                    <>
                      <Copy className="h-3.5 w-3.5" />
                      Salin Kunci
                    </>
                  )}
                </button>
              </div>
              <p className="mt-2.5 break-all rounded-xl border border-slate-100 bg-slate-50 p-3 font-mono text-xs text-slate-800">
                {tenantQuery.data?.public_key_ed25519 || "Memuat public key..."}
              </p>
              <p className="mt-2 text-[11px] text-slate-500">
                Kunci privat dienkripsi AES-256-GCM di server dan hanya digunakan
                oleh background worker saat mencetak transkrip PDF.
              </p>
            </div>
          </div>
        )}
      </section>
    </>
  );
}

export default function DashboardPage() {
  return (
    <AppShell
      title="Beranda Akademik"
      subtitle="Ringkasan institusi aktif, direktori civitas akademika, dan status isolasi multi-tenant"
    >
      {(session) => <DashboardContent session={session} />}
    </AppShell>
  );
}
