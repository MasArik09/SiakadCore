"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  Building2,
  Database,
  GraduationCap,
  KeyRound,
  Loader2,
  Lock,
  ShieldCheck,
  Sparkles,
  UserCheck,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import { ApiError, demoSwitch, fetchDemoAccounts, login } from "@/lib/api";
import { formatRole, getCampusTheme, roleBadgeClass } from "@/lib/theme";

export default function LoginPage() {
  const router = useRouter();
  const { session, hydrated, setSession } = useAuth();

  const [tenantCode, setTenantCode] = useState("kampus-a");
  const [email, setEmail] = useState("admin@kampus-a.ac.id");
  const [password, setPassword] = useState("Password123!");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [switchingKey, setSwitchingKey] = useState<string | null>(null);

  useEffect(() => {
    if (hydrated && session) {
      router.replace("/dashboard");
    }
  }, [hydrated, session, router]);

  const demoQuery = useQuery({
    queryKey: ["demo-accounts"],
    queryFn: fetchDemoAccounts,
  });

  const loginMutation = useMutation({
    mutationFn: login,
    onSuccess: (next) => {
      setErrorMsg(null);
      setSession(next);
      router.replace("/dashboard");
    },
    onError: (err) => {
      setErrorMsg(
        err instanceof ApiError ? err.message : "Gagal terhubung ke server API."
      );
    },
  });

  const switchMutation = useMutation({
    mutationFn: demoSwitch,
    onSuccess: (next) => {
      setErrorMsg(null);
      setSwitchingKey(null);
      setSession(next);
      router.replace("/dashboard");
    },
    onError: (err) => {
      setSwitchingKey(null);
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "Gagal berpindah ke akun demo."
      );
    },
  });

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setErrorMsg(null);
    loginMutation.mutate({ tenant_code: tenantCode, email, password });
  }

  function handleQuickSwitch(code: string, userEmail: string, role: string) {
    setErrorMsg(null);
    const key = `${code}:${userEmail}`;
    setSwitchingKey(key);
    switchMutation.mutate({ tenant_code: code, email: userEmail, role });
  }

  return (
    <main className="min-h-screen bg-gradient-to-br from-slate-50 via-white to-indigo-50/40 px-4 py-10 sm:px-6 lg:px-8">
      <div className="mx-auto max-w-6xl">
        {/* Header Brand */}
        <div className="mb-8 flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-slate-900 text-white shadow-sm">
              <GraduationCap className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-xl font-bold tracking-tight text-slate-900">
                SiakadCore
              </h1>
              <p className="text-xs font-medium text-slate-500">
                Multi-Tenant Academic ERP &amp; Enrollment Engine
              </p>
            </div>
          </div>

          <div className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1.5 text-xs font-semibold text-emerald-800">
            <ShieldCheck className="h-4 w-4 text-emerald-600" />
            PostgreSQL 16 FORCE RLS Active
          </div>
        </div>

        <div className="grid grid-cols-1 gap-8 lg:grid-cols-12">
          {/* Left: Standard Login Form */}
          <section className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8 lg:col-span-5">
            <div>
              <h2 className="text-lg font-semibold text-slate-900">
                Masuk ke Portal Kampus
              </h2>
              <p className="mt-1 text-sm text-slate-500">
                Identitas tenant diverifikasi pada header{" "}
                <code className="rounded bg-slate-100 px-1.5 py-0.5 text-xs text-slate-700">
                  X-Tenant-Code
                </code>{" "}
                dan klaim JWT di setiap transaksi.
              </p>

              {errorMsg && (
                <div className="mt-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
                  {errorMsg}
                </div>
              )}

              <form onSubmit={handleSubmit} className="mt-6 space-y-4">
                <div>
                  <label
                    htmlFor="tenantCode"
                    className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-slate-600"
                  >
                    Kode Kampus (Tenant)
                  </label>
                  <div className="relative">
                    <Building2 className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <select
                      id="tenantCode"
                      value={tenantCode}
                      onChange={(e) => setTenantCode(e.target.value)}
                      className="w-full rounded-xl border border-slate-300 bg-white py-2.5 pr-3 pl-9 text-sm text-slate-900 outline-none transition focus:border-slate-900 focus:ring-2 focus:ring-slate-900/10"
                    >
                      <option value="kampus-a">
                        kampus-a — Universitas Nusantara (Kampus A)
                      </option>
                      <option value="kampus-b">
                        kampus-b — Institut Teknologi Merdeka (Kampus B)
                      </option>
                    </select>
                  </div>
                </div>

                <div>
                  <label
                    htmlFor="email"
                    className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-slate-600"
                  >
                    Email
                  </label>
                  <input
                    id="email"
                    type="email"
                    required
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="admin@kampus-a.ac.id"
                    className="w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 text-sm text-slate-900 outline-none transition focus:border-slate-900 focus:ring-2 focus:ring-slate-900/10"
                  />
                </div>

                <div>
                  <label
                    htmlFor="password"
                    className="mb-1.5 block text-xs font-semibold uppercase tracking-wide text-slate-600"
                  >
                    Kata Sandi
                  </label>
                  <div className="relative">
                    <Lock className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <input
                      id="password"
                      type="password"
                      required
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="w-full rounded-xl border border-slate-300 bg-white py-2.5 pr-3.5 pl-9 text-sm text-slate-900 outline-none transition focus:border-slate-900 focus:ring-2 focus:ring-slate-900/10"
                    />
                  </div>
                </div>

                <button
                  type="submit"
                  disabled={loginMutation.isPending}
                  className="mt-2 inline-flex w-full items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {loginMutation.isPending ? (
                    <>
                      <Loader2 className="h-4 w-4 animate-spin" />
                      Memverifikasi...
                    </>
                  ) : (
                    <>
                      Masuk
                      <ArrowRight className="h-4 w-4" />
                    </>
                  )}
                </button>
              </form>
            </div>

            <div className="mt-8 grid grid-cols-2 gap-3 border-t border-slate-100 pt-5 text-xs text-slate-500">
              <div className="flex items-start gap-2">
                <Database className="mt-0.5 h-4 w-4 shrink-0 text-slate-400" />
                <span>
                  Role DB <code className="text-slate-700">siakad_app_user</code>{" "}
                  (non-superuser)
                </span>
              </div>
              <div className="flex items-start gap-2">
                <KeyRound className="mt-0.5 h-4 w-4 shrink-0 text-slate-400" />
                <span>
                  Password demo: <code className="text-slate-700">Password123!</code>
                </span>
              </div>
            </div>
          </section>

          {/* Right: One-Click Role Switcher */}
          <section className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8 lg:col-span-7">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Sparkles className="h-5 w-5 text-indigo-600" />
                <h2 className="text-lg font-semibold text-slate-900">
                  One-Click Role Switcher
                </h2>
              </div>
              <span className="rounded-full bg-slate-100 px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide text-slate-600">
                Mode Demo Lokal
              </span>
            </div>
            <p className="mt-1 text-sm text-slate-500">
              Berpindah instan antar-kampus dan peran untuk menguji isolasi data
              PostgreSQL RLS secara langsung tanpa mengetik ulang kata sandi.
            </p>

            {demoQuery.isLoading && (
              <div className="mt-8 flex items-center justify-center gap-2 py-12 text-sm text-slate-500">
                <Loader2 className="h-4 w-4 animate-spin" />
                Memuat daftar akun demo...
              </div>
            )}

            {demoQuery.isError && (
              <div className="mt-6 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800">
                Tidak dapat memuat akun demo dari API. Pastikan backend berjalan
                dan{" "}
                <code className="rounded bg-amber-100 px-1 py-0.5 text-xs">
                  ENABLE_DEMO_MODE=true
                </code>
                .
              </div>
            )}

            {demoQuery.data && (
              <div className="mt-6 space-y-6">
                {demoQuery.data.map((group) => {
                  const theme = getCampusTheme(group.tenant.code);
                  return (
                    <div
                      key={group.tenant.id}
                      className={`rounded-2xl border p-4 ${theme.border} ${theme.softBg}`}
                    >
                      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span
                            className={`h-2.5 w-2.5 rounded-full ${theme.dot}`}
                          />
                          <h3 className="text-sm font-bold text-slate-900">
                            {group.tenant.name}
                          </h3>
                        </div>
                        <code
                          className={`rounded-md border px-2 py-0.5 text-xs font-semibold ${theme.badge}`}
                        >
                          {group.tenant.code}
                        </code>
                      </div>

                      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                        {group.users.map((u) => {
                          const key = `${group.tenant.code}:${u.email}`;
                          const isSwitching = switchingKey === key;
                          return (
                            <button
                              key={u.id}
                              type="button"
                              disabled={switchMutation.isPending}
                              onClick={() =>
                                handleQuickSwitch(
                                  group.tenant.code,
                                  u.email,
                                  u.role
                                )
                              }
                              className="group flex items-center justify-between rounded-xl border border-white/80 bg-white px-3.5 py-3 text-left shadow-xs transition hover:border-slate-300 hover:shadow-sm disabled:cursor-not-allowed disabled:opacity-60"
                            >
                              <div className="min-w-0 pr-2">
                                <div className="flex items-center gap-1.5">
                                  <span
                                    className={`inline-flex rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${roleBadgeClass(
                                      u.role
                                    )}`}
                                  >
                                    {formatRole(u.role)}
                                  </span>
                                </div>
                                <p className="mt-1.5 truncate text-sm font-semibold text-slate-900">
                                  {u.full_name}
                                </p>
                                <p className="truncate text-xs text-slate-500">
                                  {u.email}
                                </p>
                              </div>
                              <div className="shrink-0 text-slate-400 transition group-hover:translate-x-0.5 group-hover:text-slate-800">
                                {isSwitching ? (
                                  <Loader2 className="h-4 w-4 animate-spin" />
                                ) : (
                                  <UserCheck className="h-4 w-4" />
                                )}
                              </div>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      </div>
    </main>
  );
}
