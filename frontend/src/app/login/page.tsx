"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  Building2,
  Eye,
  EyeOff,
  GitBranch,
  GraduationCap,
  KeyRound,
  Loader2,
  Lock,
  Mail,
  ShieldCheck,
  Sparkles,
  Zap,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import { Avatar, FeedbackAlert } from "@/components/ui";
import { ApiError, demoSwitch, fetchDemoAccounts, login } from "@/lib/api";
import {
  formatRole,
  getCampusTheme,
  roleBadgeClass,
  roleDescription,
} from "@/lib/theme";

export default function LoginPage() {
  const router = useRouter();
  const { session, hydrated, setSession } = useAuth();

  const [tenantCode, setTenantCode] = useState("kampus-a");
  const [email, setEmail] = useState("mahasiswa@kampus-a.ac.id");
  const [password, setPassword] = useState("Password123!");
  const [showPassword, setShowPassword] = useState(false);
  const [selectedCampusTab, setSelectedCampusTab] = useState<string>("all");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [switchingKey, setSwitchingKey] = useState<string | null>(null);

  useEffect(() => {
    if (hydrated && session) {
      router.replace(
        session.user.role === "mahasiswa" ? "/krs" : "/dashboard"
      );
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
        err instanceof ApiError
          ? err.message
          : "Gagal terhubung ke server API."
      );
    },
  });

  const switchMutation = useMutation({
    mutationFn: demoSwitch,
    onSuccess: (next) => {
      setErrorMsg(null);
      setSwitchingKey(null);
      setSession(next);
      router.replace(next.user.role === "mahasiswa" ? "/krs" : "/dashboard");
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

  const visibleGroups =
    selectedCampusTab === "all"
      ? demoQuery.data || []
      : (demoQuery.data || []).filter(
          (g) => g.tenant.code === selectedCampusTab
        );

  return (
    <main className="min-h-screen bg-[#f4f6fa]">
      <div className="grid min-h-screen w-full grid-cols-1 lg:grid-cols-12">
        {/* Left Brand & Standard Sign-In Column (Full-Bleed) */}
        <section className="relative flex flex-col justify-between overflow-hidden bg-gradient-to-br from-[#0b1930] via-[#122647] to-[#1a3663] px-6 py-8 text-white sm:px-10 lg:col-span-5 lg:px-12 lg:py-10">
          <div className="bg-academic-grid pointer-events-none absolute inset-0 opacity-60" />

          {/* Top Brand Header */}
          <div className="relative z-10 mx-auto flex w-full max-w-md items-center justify-between gap-3">
            <div className="flex items-center gap-3">
              <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-white/12 ring-1 ring-white/20 backdrop-blur-xs">
                <GraduationCap className="h-6 w-6 text-white" />
              </div>
              <div>
                <p className="text-lg font-bold tracking-tight">SiakadCore</p>
                <p className="text-xs text-indigo-200/80">
                  Multi-Tenant Academic ERP
                </p>
              </div>
            </div>
            <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-emerald-400/30 bg-emerald-400/10 px-3 py-1 text-[11px] font-semibold text-emerald-300">
              <ShieldCheck className="h-3.5 w-3.5" />
              RLS Enforced
            </span>
          </div>

          {/* Vertically Centered Headline + Login Card */}
          <div className="relative z-10 mx-auto my-auto w-full max-w-md py-8">
            <h1 className="text-balance text-2xl font-extrabold leading-tight tracking-tight text-white sm:text-3xl">
              Satu Platform, Banyak Kampus, Nol Kebocoran Data.
            </h1>
            <p className="mt-2.5 text-sm leading-relaxed text-indigo-100/80">
              Dirancang dengan isolasi PostgreSQL Row-Level Security, mesin KRS
              tahan lonjakan trafik, dan validasi kurikulum berbasis graf
              asiklik.
            </p>

            {/* Clean Login Card */}
            <div className="mt-6 rounded-2xl border border-white/15 bg-white p-6 text-slate-900 shadow-2xl shadow-slate-950/30">
              <h2 className="text-base font-bold text-slate-900">
                Masuk dengan Kredensial
              </h2>
              <p className="mt-0.5 text-xs text-slate-500">
                Pilih institusi kampus dan masukkan akun terdaftar Anda.
              </p>

              {errorMsg && (
                <div className="mt-4">
                  <FeedbackAlert
                    type="error"
                    text={errorMsg}
                    onClose={() => setErrorMsg(null)}
                  />
                </div>
              )}

              <form onSubmit={handleSubmit} className="mt-5 space-y-4">
                <div>
                  <label
                    htmlFor="tenantCode"
                    className="mb-1.5 block text-xs font-semibold text-slate-700"
                  >
                    Institusi Kampus
                  </label>
                  <div className="relative">
                    <Building2 className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <select
                      id="tenantCode"
                      value={tenantCode}
                      onChange={(e) => setTenantCode(e.target.value)}
                      className="w-full cursor-pointer rounded-xl border border-slate-300 bg-white py-2.5 pr-3 pl-10 text-sm font-medium text-slate-900 outline-none transition focus:border-indigo-600 focus:ring-2 focus:ring-indigo-600/15"
                    >
                      <option value="kampus-a">
                        Universitas Nusantara (kampus-a)
                      </option>
                      <option value="kampus-b">
                        Institut Teknologi Merdeka (kampus-b)
                      </option>
                    </select>
                  </div>
                </div>

                <div>
                  <label
                    htmlFor="email"
                    className="mb-1.5 block text-xs font-semibold text-slate-700"
                  >
                    Email Kampus
                  </label>
                  <div className="relative">
                    <Mail className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <input
                      id="email"
                      type="email"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="nama@kampus-a.ac.id"
                      className="w-full rounded-xl border border-slate-300 bg-white py-2.5 pr-3.5 pl-10 text-sm text-slate-900 outline-none transition focus:border-indigo-600 focus:ring-2 focus:ring-indigo-600/15"
                    />
                  </div>
                </div>

                <div>
                  <div className="mb-1.5 flex items-center justify-between">
                    <label
                      htmlFor="password"
                      className="block text-xs font-semibold text-slate-700"
                    >
                      Kata Sandi
                    </label>
                    <span className="font-mono text-[11px] text-slate-400">
                      Demo: Password123!
                    </span>
                  </div>
                  <div className="relative">
                    <Lock className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <input
                      id="password"
                      type={showPassword ? "text" : "password"}
                      required
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="w-full rounded-xl border border-slate-300 bg-white py-2.5 pr-10 pl-10 text-sm text-slate-900 outline-none transition focus:border-indigo-600 focus:ring-2 focus:ring-indigo-600/15"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword((v) => !v)}
                      aria-label={
                        showPassword
                          ? "Sembunyikan kata sandi"
                          : "Tampilkan kata sandi"
                      }
                      className="absolute top-1/2 right-2.5 -translate-y-1/2 cursor-pointer rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
                    >
                      {showPassword ? (
                        <EyeOff className="h-4 w-4" />
                      ) : (
                        <Eye className="h-4 w-4" />
                      )}
                    </button>
                  </div>
                </div>

                <button
                  type="submit"
                  disabled={loginMutation.isPending}
                  className="inline-flex w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-indigo-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-600 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {loginMutation.isPending ? (
                    <>
                      <Loader2 className="h-4 w-4 animate-spin" />
                      Memverifikasi...
                    </>
                  ) : (
                    <>
                      Masuk ke Portal
                      <ArrowRight className="h-4 w-4" />
                    </>
                  )}
                </button>
              </form>
            </div>
          </div>

          {/* Engineering Trust Footer */}
          <div className="relative z-10 mx-auto grid w-full max-w-md grid-cols-3 gap-2.5 border-t border-white/10 pt-5 text-[11px] text-indigo-100/80">
            <div className="flex items-center gap-1.5">
              <ShieldCheck className="h-4 w-4 shrink-0 text-emerald-400" />
              <span>FORCE RLS</span>
            </div>
            <div className="flex items-center gap-1.5">
              <Zap className="h-4 w-4 shrink-0 text-amber-300" />
              <span>KRS 500 VU</span>
            </div>
            <div className="flex items-center gap-1.5">
              <GitBranch className="h-4 w-4 shrink-0 text-sky-300" />
              <span>DAG Kahn</span>
            </div>
          </div>
        </section>

        {/* Right: One-Click Role Switcher Workspace */}
        <section className="flex flex-col justify-center px-6 py-8 sm:px-10 lg:col-span-7 lg:px-12 lg:py-10">
          <div className="mx-auto w-full max-w-2xl">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="inline-flex items-center gap-1.5 rounded-full border border-indigo-200 bg-indigo-50 px-3 py-1 text-xs font-semibold text-indigo-700">
                  <Sparkles className="h-3.5 w-3.5" />
                  Akses Instan Mode Demo
                </div>
                <h2 className="mt-3 text-2xl font-bold tracking-tight text-slate-900">
                  Coba Langsung Berdasarkan Peran
                </h2>
                <p className="mt-1 text-sm text-slate-500">
                  Klik salah satu kartu akun di bawah untuk langsung masuk tanpa
                  mengetik sandi dan menguji isolasi data antar-kampus.
                </p>
              </div>
            </div>

            {/* Campus Filter Tabs */}
            {demoQuery.data && demoQuery.data.length > 1 && (
              <div className="mt-6 inline-flex rounded-xl border border-slate-200 bg-white p-1 shadow-2xs">
                <button
                  type="button"
                  onClick={() => setSelectedCampusTab("all")}
                  className={`cursor-pointer rounded-lg px-3.5 py-1.5 text-xs font-semibold transition ${
                    selectedCampusTab === "all"
                      ? "bg-slate-900 text-white shadow-2xs"
                      : "text-slate-600 hover:text-slate-900"
                  }`}
                >
                  Semua Kampus
                </button>
                {demoQuery.data.map((g) => (
                  <button
                    key={g.tenant.id}
                    type="button"
                    onClick={() => setSelectedCampusTab(g.tenant.code)}
                    className={`cursor-pointer rounded-lg px-3.5 py-1.5 text-xs font-semibold transition ${
                      selectedCampusTab === g.tenant.code
                        ? "bg-slate-900 text-white shadow-2xs"
                        : "text-slate-600 hover:text-slate-900"
                    }`}
                  >
                    {getCampusTheme(g.tenant.code).shortLabel}
                  </button>
                ))}
              </div>
            )}

            {demoQuery.isLoading && (
              <div className="mt-8 grid grid-cols-1 gap-4 sm:grid-cols-2">
                {Array.from({ length: 4 }).map((_, i) => (
                  <div
                    key={i}
                    className="h-28 animate-pulse rounded-2xl border border-slate-200 bg-white p-4"
                  />
                ))}
              </div>
            )}

            {demoQuery.isError && (
              <div className="mt-6">
                <FeedbackAlert
                  type="error"
                  text="Tidak dapat memuat akun demo dari server API. Pastikan container API berjalan dan ENABLE_DEMO_MODE=true."
                />
              </div>
            )}

            {demoQuery.data && (
              <div className="mt-6 space-y-6">
                {visibleGroups.map((group) => {
                  const theme = getCampusTheme(group.tenant.code);
                  return (
                    <div
                      key={group.tenant.id}
                      className="rounded-3xl border border-slate-200/90 bg-white p-5 shadow-[0_1px_3px_rgba(15,23,42,0.04)]"
                    >
                      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2.5">
                          <span
                            className={`h-3 w-3 rounded-full ${theme.dot}`}
                          />
                          <h3 className="text-sm font-bold text-slate-900">
                            {group.tenant.name}
                          </h3>
                        </div>
                        <span
                          className={`shrink-0 whitespace-nowrap rounded-lg border px-2.5 py-0.5 font-mono text-[11px] font-semibold ${theme.badge}`}
                        >
                          {group.tenant.code}
                        </span>
                      </div>

                      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
                              className="group flex cursor-pointer items-start gap-3 rounded-2xl border border-slate-200/80 bg-slate-50/50 p-3.5 text-left transition duration-150 hover:border-slate-300 hover:bg-white hover:shadow-md hover:shadow-slate-900/[0.04] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-600 disabled:cursor-not-allowed disabled:opacity-60"
                            >
                              <Avatar
                                name={u.full_name}
                                role={u.role}
                                size="md"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center justify-between gap-2">
                                  <span
                                    className={`inline-flex rounded-md border px-2 py-0.5 text-[10px] font-bold ${roleBadgeClass(
                                      u.role
                                    )}`}
                                  >
                                    {formatRole(u.role)}
                                  </span>
                                  {isSwitching ? (
                                    <Loader2 className="h-4 w-4 shrink-0 animate-spin text-indigo-600" />
                                  ) : (
                                    <ArrowRight className="h-4 w-4 shrink-0 text-slate-300 transition group-hover:translate-x-0.5 group-hover:text-slate-700" />
                                  )}
                                </div>
                                <p className="mt-1.5 truncate text-sm font-bold text-slate-900">
                                  {u.full_name}
                                </p>
                                <p className="mt-0.5 line-clamp-2 text-xs leading-relaxed text-slate-500">
                                  {roleDescription(u.role)}
                                </p>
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

            <div className="mt-6 flex items-center gap-2 text-xs text-slate-500">
              <KeyRound className="h-3.5 w-3.5 text-slate-400" />
              <span>
                Seluruh akun demo terhubung ke role DB non-superuser{" "}
                <code className="rounded bg-slate-200/70 px-1.5 py-0.5 font-mono text-[11px] text-slate-700">
                  siakad_app_user
                </code>
                .
              </span>
            </div>
          </div>
        </section>
      </div>
    </main>
  );
}
