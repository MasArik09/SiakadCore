"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  BookOpenText,
  Check,
  CheckCircle2,
  Clock,
  Copy,
  CreditCard,
  ExternalLink,
  FlaskConical,
  KeyRound,
  Layers,
  Loader2,
  Lock,
  RotateCcw,
  ShieldAlert,
  ShieldCheck,
  Unlock,
  Zap,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  Avatar,
  FeedbackAlert,
  RoleSwitchBanner,
  StatCard,
  TableSkeleton,
} from "@/components/ui";
import {
  ApiError,
  fetchInvoiceLedger,
  fetchMyInvoices,
  fetchTenantInvoices,
  runPaymentSimulator,
} from "@/lib/api";
import {
  formatInvoiceStatus,
  formatRupiah,
  getCampusTheme,
} from "@/lib/theme";
import type {
  AuthSession,
  Invoice,
  LedgerEntry,
  SimulatorAction,
  SimulatorActionResult,
} from "@/lib/types";

function InvoiceStatusPill({ status }: { status: Invoice["status"] }) {
  const cfg = formatInvoiceStatus(status);
  return (
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-semibold ${cfg.badgeClass}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${cfg.dotClass}`} />
      {cfg.label}
    </span>
  );
}

function LedgerTypeBadge({ type }: { type: LedgerEntry["entry_type"] }) {
  if (type === "CREDIT") {
    return (
      <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 font-mono text-[11px] font-bold text-emerald-700">
        CREDIT
      </span>
    );
  }
  if (type === "REVERSAL") {
    return (
      <span className="inline-flex rounded-md border border-violet-200 bg-violet-50 px-2 py-0.5 font-mono text-[11px] font-bold text-violet-700">
        REVERSAL
      </span>
    );
  }
  return (
    <span className="inline-flex rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 font-mono text-[11px] font-bold text-amber-800">
      DEBIT
    </span>
  );
}

function formatDateTime(iso: string): string {
  try {
    return new Intl.DateTimeFormat("id-ID", {
      dateStyle: "medium",
      timeStyle: "short",
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

function BillingContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const isStudent = session.user.role === "mahasiswa";
  const isAdmin =
    session.user.role === "admin_kampus" ||
    session.user.role === "admin_prodi" ||
    session.user.role === "super_admin";

  const [copiedVA, setCopiedVA] = useState(false);
  const [selectedAdminInvoiceId, setSelectedAdminInvoiceId] = useState<
    string | null
  >(null);
  const [simResult, setSimResult] = useState<SimulatorActionResult | null>(
    null
  );
  const [busyAction, setBusyAction] = useState<SimulatorAction | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const myInvoicesQuery = useQuery({
    queryKey: ["my-invoices", session.user.id],
    queryFn: () => fetchMyInvoices(session),
    enabled: isStudent,
  });

  const tenantInvoicesQuery = useQuery({
    queryKey: ["tenant-invoices", session.tenant.id],
    queryFn: () => fetchTenantInvoices(session),
    enabled: isAdmin,
  });

  const activeInvoice = useMemo(() => {
    if (isStudent) {
      const list = myInvoicesQuery.data?.data || [];
      return list.find((inv) => inv.status !== "CANCELLED") || list[0] || null;
    }
    if (isAdmin) {
      const list = tenantInvoicesQuery.data || [];
      if (selectedAdminInvoiceId) {
        const found = list.find((inv) => inv.id === selectedAdminInvoiceId);
        if (found) return found;
      }
      return list.find((inv) => inv.status !== "CANCELLED") || list[0] || null;
    }
    return null;
  }, [
    isStudent,
    isAdmin,
    myInvoicesQuery.data,
    tenantInvoicesQuery.data,
    selectedAdminInvoiceId,
  ]);

  const adminLedgerQuery = useQuery({
    queryKey: ["invoice-ledger", activeInvoice?.id],
    queryFn: () => fetchInvoiceLedger(session, activeInvoice!.id),
    enabled: isAdmin && Boolean(activeInvoice?.id),
  });

  const ledgerEntries = isStudent
    ? myInvoicesQuery.data?.ledger || []
    : adminLedgerQuery.data?.data || [];

  const simMutation = useMutation({
    mutationFn: (action: SimulatorAction) => {
      setBusyAction(action);
      setErrorMsg(null);
      return runPaymentSimulator(session, {
        action,
        invoice_id: activeInvoice?.id,
      });
    },
    onSuccess: (res) => {
      setBusyAction(null);
      setSimResult(res);
      if (isAdmin && res.invoice?.id) {
        setSelectedAdminInvoiceId(res.invoice.id);
      }
      queryClient.invalidateQueries({ queryKey: ["my-invoices"] });
      queryClient.invalidateQueries({ queryKey: ["tenant-invoices"] });
      queryClient.invalidateQueries({ queryKey: ["invoice-ledger"] });
    },
    onError: (err) => {
      setBusyAction(null);
      setErrorMsg(
        err instanceof ApiError
          ? `[HTTP ${err.status}] ${err.message}`
          : "Gagal menjalankan skenario simulator pembayaran."
      );
    },
  });

  function handleCopyVA(va: string) {
    navigator.clipboard?.writeText(va);
    setCopiedVA(true);
    setTimeout(() => setCopiedVA(false), 1800);
  }

  const isPaid = activeInvoice?.status === "PAID";
  const activeProvider = myInvoicesQuery.data?.meta.provider || "mock";
  const isPayMock = activeProvider === "paymock";

  if (!isStudent && !isAdmin) {
    return (
      <RoleSwitchBanner
        session={session}
        targetRole="mahasiswa"
        title="Halaman Tagihan UKT Khusus Mahasiswa & Admin Kampus"
        description={`Beralih ke akun Mahasiswa ${theme.shortLabel} dalam satu klik untuk melihat tagihan UKT, menguji 5 skenario Panel Simulator Payment Gateway, dan memeriksa buku besar append-only.`}
      />
    );
  }

  return (
    <div className="space-y-6">
      {/* KRS Eligibility Banner for Students */}
      {isStudent && activeInvoice && (
        <section
          className={`flex flex-col gap-4 rounded-3xl border p-5 sm:flex-row sm:items-center sm:justify-between sm:p-6 ${
            isPaid
              ? "border-emerald-200 bg-gradient-to-r from-emerald-50 via-emerald-50/60 to-white"
              : "border-amber-200 bg-gradient-to-r from-amber-50 via-amber-50/60 to-white"
          }`}
        >
          <div className="flex items-start gap-3.5">
            <div
              className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl ${
                isPaid
                  ? "bg-emerald-100 text-emerald-700"
                  : "bg-amber-100 text-amber-700"
              }`}
            >
              {isPaid ? (
                <Unlock className="h-5 w-5" />
              ) : (
                <Lock className="h-5 w-5" />
              )}
            </div>
            <div>
              <p className="text-sm font-bold text-slate-900">
                {isPaid
                  ? "UKT Semester Aktif Lunas — Akses Pengisian KRS Terbuka"
                  : activeInvoice.status === "LATE_PAYMENT_REVIEW"
                  ? "Pembayaran Masuk Setelah Kedaluwarsa — Menunggu Tinjauan Keuangan"
                  : "KRS Terkunci — Selesaikan Tagihan UKT Terlebih Dahulu"}
              </p>
              <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
                {isPaid
                  ? "Modul Enrollment (KRS) telah memverifikasi status lunas Anda dari buku besar UKT. Anda dapat langsung mengajukan kelas."
                  : "Mencoba mengajukan KRS sebelum status tagihan menjadi Lunas (PAID) akan ditolak otomatis oleh mesin KRS (HTTP 402 Payment Required)."}
              </p>
            </div>
          </div>

          <Link
            href="/krs"
            className={`inline-flex shrink-0 items-center justify-center gap-2 rounded-xl px-4 py-2.5 text-xs font-bold text-white shadow-xs transition ${
              isPaid
                ? "bg-emerald-600 hover:bg-emerald-700"
                : "bg-slate-900 hover:bg-slate-800"
            }`}
          >
            {isPaid ? "Lanjut Isi KRS" : "Uji Penolakan KRS (402)"}
            <ArrowRight className="h-4 w-4" />
          </Link>
        </section>
      )}

      {/* KPI Strip */}
      <section className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Nominal Tagihan UKT"
          value={
            activeInvoice ? formatRupiah(activeInvoice.total_amount) : "—"
          }
          hint={activeInvoice?.term_name || "Semester aktif"}
          icon={<CreditCard className={`h-4 w-4 ${theme.accentText}`} />}
        />

        <StatCard
          label="Sisa Saldo (Agregasi Ledger)"
          value={
            activeInvoice ? formatRupiah(activeInvoice.balance_due) : "—"
          }
          hint="Dihitung dari SUM(DEBIT) − SUM(CREDIT)"
          tone={
            activeInvoice && activeInvoice.balance_due === 0
              ? "emerald"
              : "amber"
          }
          icon={<BookOpenText className="h-4 w-4 text-emerald-600" />}
        />

        <StatCard
          label="Status & Optimistic Lock"
          value={
            activeInvoice ? (
              <InvoiceStatusPill status={activeInvoice.status} />
            ) : (
              "—"
            )
          }
          hint={
            activeInvoice
              ? `Optimistic version v${activeInvoice.version}`
              : "—"
          }
          icon={<Layers className="h-4 w-4 text-violet-600" />}
        />

        <StatCard
          label="Integritas Buku Besar"
          value="Append-Only"
          hint="PostgreSQL trigger menolak UPDATE & DELETE"
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4 text-emerald-600" />}
        />
      </section>

      {errorMsg && (
        <FeedbackAlert
          type="error"
          text={errorMsg}
          onClose={() => setErrorMsg(null)}
        />
      )}

      {/* Active Invoice Details + Payment Gateway Simulator */}
      <section className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left: Invoice & VA Card */}
        <div className="flex flex-col justify-between rounded-3xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)] lg:col-span-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-base font-bold text-slate-900">
                Detail Tagihan Aktif
              </h2>
              {activeInvoice && (
                <InvoiceStatusPill status={activeInvoice.status} />
              )}
            </div>
            <p className="mt-0.5 text-xs text-slate-500">
              Nomor Virtual Account diterbitkan melalui{" "}
              <code className="rounded bg-slate-100 px-1 py-0.5 font-mono text-[11px] text-slate-700">
                {isPayMock || activeInvoice?.checkout_url
                  ? "PayMock Studio"
                  : "MockPaymentProvider"}
              </code>
              .
            </p>

            {!activeInvoice ? (
              <div className="mt-6 rounded-2xl border border-dashed border-slate-200 bg-slate-50 p-6 text-center text-xs text-slate-500">
                Belum ada tagihan aktif. Klik{" "}
                <strong>Reset / Terbitkan Tagihan Baru</strong> di Panel
                Simulator.
              </div>
            ) : (
              <div className="mt-5 space-y-4">
                <div className="rounded-2xl border border-slate-200 bg-slate-50/80 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[10px] font-bold uppercase tracking-wider text-slate-400">
                      Virtual Account Pembayaran
                    </span>
                    <button
                      type="button"
                      onClick={() => handleCopyVA(activeInvoice.provider_va_number)}
                      className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 transition hover:bg-slate-100"
                    >
                      {copiedVA ? (
                        <>
                          <Check className="h-3 w-3 text-emerald-600" />
                          Tersalin
                        </>
                      ) : (
                        <>
                          <Copy className="h-3 w-3" />
                          Salin VA
                        </>
                      )}
                    </button>
                  </div>
                  <p className="mt-1.5 font-mono text-lg font-extrabold tracking-wider text-slate-900 tabular-nums">
                    {activeInvoice.provider_va_number || "Menunggu pemilihan channel"}
                  </p>
                  {activeInvoice.checkout_url && (
                    <div className="mt-3 flex flex-wrap gap-2">
                      <a
                        href={activeInvoice.checkout_url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-xs font-bold text-white shadow-2xs transition hover:bg-indigo-700"
                      >
                        Buka PayMock Checkout
                        <ExternalLink className="h-3.5 w-3.5" />
                      </a>
                      <a
                        href="http://localhost:4050/simulator"
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 transition hover:bg-slate-100"
                      >
                        MockBank Simulator
                        <ExternalLink className="h-3 w-3" />
                      </a>
                    </div>
                  )}
                </div>

                <dl className="space-y-2.5 text-xs">
                  <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2">
                    <dt className="text-slate-500">Mahasiswa</dt>
                    <dd className="font-semibold text-slate-900">
                      {activeInvoice.student_name}
                      {activeInvoice.student_nim
                        ? ` (${activeInvoice.student_nim})`
                        : ""}
                    </dd>
                  </div>
                  <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2">
                    <dt className="text-slate-500">Semester</dt>
                    <dd className="font-semibold text-slate-900">
                      {activeInvoice.term_name || activeInvoice.term_code}
                    </dd>
                  </div>
                  {activeInvoice.provider_payment_id && (
                    <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2">
                      <dt className="text-slate-500">PayMock Payment ID</dt>
                      <dd className="font-mono font-semibold text-indigo-700">
                        {activeInvoice.provider_payment_id}
                      </dd>
                    </div>
                  )}
                  <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2">
                    <dt className="text-slate-500">Total DEBIT / CREDIT</dt>
                    <dd className="font-mono font-semibold text-slate-800 tabular-nums">
                      {formatRupiah(activeInvoice.total_debit)} /{" "}
                      {formatRupiah(activeInvoice.total_credit)}
                    </dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt className="flex items-center gap-1 text-slate-500">
                      <Clock className="h-3.5 w-3.5" />
                      Batas Bayar
                    </dt>
                    <dd className="font-semibold text-slate-800 tabular-nums">
                      {formatDateTime(activeInvoice.expires_at)}
                    </dd>
                  </div>
                </dl>
              </div>
            )}
          </div>

          <div className="mt-6 rounded-2xl border border-slate-100 bg-slate-50/70 p-3.5 text-[11px] text-slate-500">
            <span className="font-semibold text-slate-700">
              Catatan Arsitektur:
            </span>{" "}
            Role DB <code className="font-mono">siakad_app_user</code> tidak
            memiliki izin <code className="font-mono">UPDATE</code> atau{" "}
            <code className="font-mono">DELETE</code> pada{" "}
            <code className="font-mono">ledger_entries</code>.
          </div>
        </div>

        {/* Right: Local Payment Gateway Simulator Panel */}
        <div className="rounded-3xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)] lg:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <FlaskConical className={`h-5 w-5 ${theme.accentText}`} />
              <h2 className="text-base font-bold text-slate-900">
                Panel Simulator Payment Gateway Lokal
              </h2>
            </div>
            <span className="rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-[11px] font-semibold text-indigo-700">
              HMAC-SHA256 + CAS Lock
            </span>
          </div>
          <p className="mt-1 text-xs text-slate-500">
            Uji langsung seluruh skenario kritis <em>webhook</em> pembayaran
            tanpa biaya vendor pihak ketiga.
          </p>

          <div className="mt-5 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {/* 1. Pay Success */}
            <button
              type="button"
              disabled={!activeInvoice || simMutation.isPending}
              onClick={() => simMutation.mutate("PAY_SUCCESS")}
              className="group flex cursor-pointer items-start gap-3 rounded-2xl border border-emerald-200 bg-emerald-50/70 p-4 text-left transition hover:border-emerald-300 hover:bg-emerald-50 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-600 text-white shadow-2xs">
                {busyAction === "PAY_SUCCESS" ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <CheckCircle2 className="h-4 w-4" />
                )}
              </div>
              <div className="min-w-0">
                <p className="text-xs font-bold text-emerald-950">
                  1. Trigger Bayar Sukses
                </p>
                <p className="mt-0.5 text-[11px] leading-relaxed text-emerald-800/80">
                  Kirim webhook HMAC valid → tulis 1 baris CREDIT &amp; ubah
                  status ke Lunas.
                </p>
              </div>
            </button>

            {/* 2. Duplicate 5x */}
            <button
              type="button"
              disabled={!activeInvoice || simMutation.isPending}
              onClick={() => simMutation.mutate("DUPLICATE_WEBHOOK_5X")}
              className="group flex cursor-pointer items-start gap-3 rounded-2xl border border-indigo-200 bg-indigo-50/70 p-4 text-left transition hover:border-indigo-300 hover:bg-indigo-50 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-indigo-600 text-white shadow-2xs">
                {busyAction === "DUPLICATE_WEBHOOK_5X" ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Zap className="h-4 w-4" />
                )}
              </div>
              <div className="min-w-0">
                <p className="text-xs font-bold text-indigo-950">
                  2. Kirim 5 Webhook Duplikat Serentak
                </p>
                <p className="mt-0.5 text-[11px] leading-relaxed text-indigo-900/75">
                  Tembak 5 goroutine paralel dengan tx ID sama → buktikan tepat
                  1 baris CREDIT.
                </p>
              </div>
            </button>

            {/* 3. Pay After Expired */}
            <button
              type="button"
              disabled={!activeInvoice || simMutation.isPending}
              onClick={() => simMutation.mutate("PAY_AFTER_EXPIRED")}
              className="group flex cursor-pointer items-start gap-3 rounded-2xl border border-violet-200 bg-violet-50/70 p-4 text-left transition hover:border-violet-300 hover:bg-violet-50 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-violet-600 text-white shadow-2xs">
                {busyAction === "PAY_AFTER_EXPIRED" ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <AlertTriangle className="h-4 w-4" />
                )}
              </div>
              <div className="min-w-0">
                <p className="text-xs font-bold text-violet-950">
                  3. Simulasi Bayar Setelah Expired
                </p>
                <p className="mt-0.5 text-[11px] leading-relaxed text-violet-900/75">
                  Uji race condition Expiry vs Payment → dana tercatat &amp;
                  status LATE_PAYMENT_REVIEW.
                </p>
              </div>
            </button>

            {/* 4. Invalid Signature */}
            <button
              type="button"
              disabled={!activeInvoice || simMutation.isPending}
              onClick={() => simMutation.mutate("INVALID_SIGNATURE")}
              className="group flex cursor-pointer items-start gap-3 rounded-2xl border border-rose-200 bg-rose-50/70 p-4 text-left transition hover:border-rose-300 hover:bg-rose-50 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-rose-600 text-white shadow-2xs">
                {busyAction === "INVALID_SIGNATURE" ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <ShieldAlert className="h-4 w-4" />
                )}
              </div>
              <div className="min-w-0">
                <p className="text-xs font-bold text-rose-950">
                  4. Kirim Signature Palsu
                </p>
                <p className="mt-0.5 text-[11px] leading-relaxed text-rose-900/75">
                  Kirim HMAC-SHA256 tidak sah → wajib ditolak HTTP 401 sebelum
                  menyentuh DB.
                </p>
              </div>
            </button>
          </div>

          {/* 5. Reset UNPAID */}
          <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-slate-50/80 px-4 py-3">
            <div className="text-xs text-slate-600">
              <span className="font-bold text-slate-800">
                Ulangi Demo dari Awal?
              </span>{" "}
              Terbitkan tagihan baru berstatus <code className="font-mono">UNPAID</code>{" "}
              dengan menulis entri <code className="font-mono">REVERSAL</code>{" "}
              (<em>append-only</em>).
            </div>
            <button
              type="button"
              disabled={simMutation.isPending}
              onClick={() => simMutation.mutate("RESET_UNPAID")}
              className="inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-bold text-slate-800 shadow-2xs transition hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {busyAction === "RESET_UNPAID" ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <RotateCcw className="h-3.5 w-3.5" />
              )}
              Reset ke Belum Lunas
            </button>
          </div>

          {/* Simulator Execution Report */}
          {simResult && (
            <div className="mt-5 rounded-2xl border border-slate-200 bg-slate-900 p-4 text-white">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-bold text-emerald-300">
                  <KeyRound className="h-3.5 w-3.5" />
                  Hasil Simulasi: {simResult.action}
                </span>
                <span className="rounded-md bg-white/10 px-2 py-0.5 font-mono text-[11px] text-slate-200 tabular-nums">
                  Total CREDIT di tagihan: {simResult.credit_entries_count}
                </span>
              </div>
              <p className="mt-2 text-xs leading-relaxed text-slate-200">
                {simResult.summary}
              </p>

              {simResult.attempts && simResult.attempts.length > 0 && (
                <div className="mt-3 space-y-1.5 border-t border-white/10 pt-3">
                  {simResult.attempts.map((a) => (
                    <div
                      key={a.attempt}
                      className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-white/[0.06] px-3 py-1.5 font-mono text-[11px]"
                    >
                      <span className="text-slate-300">
                        Request #{a.attempt} · HTTP {a.http_status}
                      </span>
                      <span
                        className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                          a.http_status === 401
                            ? "bg-rose-500/20 text-rose-300"
                            : a.idempotent
                            ? "bg-amber-500/20 text-amber-300"
                            : a.http_status === 200
                            ? "bg-emerald-500/20 text-emerald-300"
                            : "bg-slate-500/30 text-slate-200"
                        }`}
                      >
                        {a.http_status === 401
                          ? "DITOLAK 401"
                          : a.idempotent
                          ? "IDEMPOTEN (ABAIKAN)"
                          : a.http_status === 200
                          ? `DIPROSES → ${a.invoice_status}`
                          : `HTTP ${a.http_status}`}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      </section>

      {/* Admin View: All Campus Invoices */}
      {isAdmin && (
        <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
          <div className="border-b border-slate-100 px-6 py-4">
            <h2 className="text-base font-bold text-slate-900">
              Daftar Tagihan UKT ({theme.shortLabel})
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Klik baris tagihan untuk meninjau buku besar dan menguji Panel
              Simulator pada tagihan tersebut.
            </p>
          </div>
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                <tr>
                  <th className="px-6 py-3.5">Mahasiswa</th>
                  <th className="px-5 py-3.5">Virtual Account</th>
                  <th className="px-5 py-3.5">Nominal / Sisa</th>
                  <th className="px-5 py-3.5">Versi</th>
                  <th className="px-6 py-3.5 text-right">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {tenantInvoicesQuery.isLoading && (
                  <TableSkeleton rows={3} cols={5} />
                )}
                {tenantInvoicesQuery.data?.map((inv) => {
                  const isSel = activeInvoice?.id === inv.id;
                  return (
                    <tr
                      key={inv.id}
                      onClick={() => setSelectedAdminInvoiceId(inv.id)}
                      className={`cursor-pointer transition ${
                        isSel
                          ? `${theme.softBg}`
                          : "bg-white hover:bg-slate-50/80"
                      }`}
                    >
                      <td className="px-6 py-4">
                        <div className="flex items-center gap-3">
                          <Avatar
                            name={inv.student_name || "Mahasiswa"}
                            role="mahasiswa"
                            size="sm"
                          />
                          <div>
                            <p className="font-semibold text-slate-900">
                              {inv.student_name}
                            </p>
                            <p className="text-xs text-slate-500">
                              {inv.student_nim || inv.student_email}
                            </p>
                          </div>
                        </div>
                      </td>
                      <td className="px-5 py-4 font-mono text-xs font-semibold text-slate-700">
                        {inv.provider_va_number}
                      </td>
                      <td className="px-5 py-4 text-xs tabular-nums">
                        <p className="font-bold text-slate-900">
                          {formatRupiah(inv.total_amount)}
                        </p>
                        <p className="text-slate-500">
                          Sisa: {formatRupiah(inv.balance_due)}
                        </p>
                      </td>
                      <td className="px-5 py-4 font-mono text-xs text-slate-500">
                        v{inv.version}
                      </td>
                      <td className="px-6 py-4 text-right">
                        <InvoiceStatusPill status={inv.status} />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Immutable Append-Only Ledger Table */}
      <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-6 py-4">
          <div>
            <h2 className="text-base font-bold text-slate-900">
              Buku Besar Permanen (Append-Only Ledger)
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Setiap tagihan (DEBIT), pelunasan (CREDIT), dan pembatalan
              (REVERSAL) dicatat permanen tanpa menimpa baris lama.
            </p>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-[11px] font-semibold text-emerald-700">
            <ShieldCheck className="h-3.5 w-3.5" />
            {ledgerEntries.length} Entri Immutable
          </span>
        </div>

        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
            <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-6 py-3.5">Waktu</th>
                <th className="px-5 py-3.5">Tipe</th>
                <th className="px-5 py-3.5">Keterangan</th>
                <th className="px-5 py-3.5">Idempotency Key (Tx ID)</th>
                <th className="px-6 py-3.5 text-right">Nominal</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {(myInvoicesQuery.isLoading || adminLedgerQuery.isLoading) && (
                <TableSkeleton rows={3} cols={5} />
              )}
              {!(myInvoicesQuery.isLoading || adminLedgerQuery.isLoading) &&
                ledgerEntries.length === 0 && (
                  <tr>
                    <td
                      colSpan={5}
                      className="px-6 py-10 text-center text-xs text-slate-400"
                    >
                      Belum ada catatan transaksi pada buku besar.
                    </td>
                  </tr>
                )}
              {ledgerEntries.map((le) => (
                <tr key={le.id} className="hover:bg-slate-50/70">
                  <td className="px-6 py-3.5 whitespace-nowrap text-xs text-slate-500 tabular-nums">
                    {formatDateTime(le.created_at)}
                  </td>
                  <td className="px-5 py-3.5">
                    <LedgerTypeBadge type={le.entry_type} />
                  </td>
                  <td className="px-5 py-3.5 text-xs font-medium text-slate-800">
                    {le.description}
                  </td>
                  <td className="px-5 py-3.5 font-mono text-xs text-slate-500">
                    {le.provider_tx_id || "—"}
                  </td>
                  <td
                    className={`whitespace-nowrap px-6 py-3.5 text-right font-mono text-xs font-bold tabular-nums ${
                      le.entry_type === "CREDIT"
                        ? "text-emerald-700"
                        : le.entry_type === "REVERSAL"
                        ? "text-violet-700"
                        : "text-slate-900"
                    }`}
                  >
                    {le.entry_type === "CREDIT" ? "− " : "+ "}
                    {formatRupiah(le.amount)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}

export default function BillingPage() {
  return (
    <AppShell
      title="Tagihan UKT & Buku Besar"
      subtitle="Buku besar keuangan append-only, verifikasi webhook HMAC-SHA256, dan simulator lokal"
    >
      {(session) => <BillingContent session={session} />}
    </AppShell>
  );
}
