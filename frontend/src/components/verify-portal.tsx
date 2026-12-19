"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  AlertOctagon,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Database,
  Fingerprint,
  GraduationCap,
  KeyRound,
  Loader2,
  QrCode,
  Search,
  ShieldAlert,
  ShieldCheck,
  XCircle,
} from "lucide-react";
import { ApiError, verifyPublicTranscript } from "@/lib/api";
import type { PublicVerificationResult } from "@/lib/types";

interface VerifyPortalProps {
  initialJobId?: string;
  initialSig?: string;
}

export function VerifyPortal({
  initialJobId = "",
  initialSig = "",
}: VerifyPortalProps) {
  const router = useRouter();
  const [jobInput, setJobInput] = useState(initialJobId);
  const [sigInput, setSigInput] = useState(initialSig);
  const [activeJobId, setActiveJobId] = useState(initialJobId);
  const [activeSig, setActiveSig] = useState(initialSig);
  const [savedOriginalSig, setSavedOriginalSig] = useState(initialSig);

  useEffect(() => {
    setJobInput(initialJobId);
    setSigInput(initialSig);
    setActiveJobId(initialJobId);
    setActiveSig(initialSig);
    if (initialSig && initialSig !== "TAMPERED_INVALID_ED25519_SIGNATURE") {
      setSavedOriginalSig(initialSig);
    }
  }, [initialJobId, initialSig]);

  const verifyQuery = useQuery({
    queryKey: ["public-verify", activeJobId, activeSig],
    queryFn: () => verifyPublicTranscript(activeJobId, activeSig || undefined),
    enabled: Boolean(activeJobId.trim()),
    retry: false,
  });

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const cleaned = jobInput.trim();
    if (!cleaned) return;
    const cleanedSig = sigInput.trim();
    setActiveJobId(cleaned);
    setActiveSig(cleanedSig);
    if (cleanedSig && cleanedSig !== "TAMPERED_INVALID_ED25519_SIGNATURE") {
      setSavedOriginalSig(cleanedSig);
    }
    const qs = cleanedSig ? `?sig=${encodeURIComponent(cleanedSig)}` : "";
    router.replace(`/verify/${encodeURIComponent(cleaned)}${qs}`);
  }

  function toggleTamperedSig(result: PublicVerificationResult) {
    const isCurrentlyTampered =
      activeSig === "TAMPERED_INVALID_ED25519_SIGNATURE";
    if (isCurrentlyTampered) {
      const restore = savedOriginalSig || "";
      setSigInput(restore);
      setActiveSig(restore);
      const qs = restore ? `?sig=${encodeURIComponent(restore)}` : "";
      router.replace(`/verify/${encodeURIComponent(result.job_id)}${qs}`);
    } else {
      if (activeSig) {
        setSavedOriginalSig(activeSig);
      } else if (result.signature_used) {
        setSavedOriginalSig(result.signature_used);
      }
      const bad = "TAMPERED_INVALID_ED25519_SIGNATURE";
      setSigInput(bad);
      setActiveSig(bad);
      router.replace(
        `/verify/${encodeURIComponent(result.job_id)}?sig=${encodeURIComponent(
          bad
        )}`
      );
    }
  }

  const data = verifyQuery.data;

  return (
    <div className="min-h-screen bg-[#f4f6fa]">
      {/* Public Institutional Header */}
      <header className="border-b border-slate-200/80 bg-[#0d1b36] text-white">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white/12 ring-1 ring-white/15">
              <GraduationCap className="h-5 w-5 text-white" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <p className="text-base font-bold tracking-tight">SiakadCore</p>
                <span className="rounded-md bg-emerald-400/20 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-emerald-300">
                  Verifikasi Publik (Tanpa Login)
                </span>
              </div>
              <p className="text-xs text-indigo-200/80">
                Portal Verifikasi Kriptografi Transkrip Akademik — Ed25519 &amp;
                Live Tamper Check
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Link
              href="/transcripts"
              className="inline-flex items-center gap-1.5 rounded-xl border border-white/15 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-white/15"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Portal Akademik
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
        {/* Manual Lookup Form */}
        <section className="rounded-3xl border border-slate-200/80 bg-white p-6 shadow-xs">
          <div className="flex items-start gap-3">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-indigo-50 text-indigo-700">
              <QrCode className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-slate-900">
                Verifikasi Keaslian Transkrip Digital
              </h1>
              <p className="mt-0.5 text-xs leading-relaxed text-slate-500">
                Pindai QR Code pada berkas PDF transkrip atau masukkan ID
                Dokumen (UUID) secara manual. Sistem memverifikasi tanda tangan
                asimetris <strong>Ed25519</strong> sekaligus mencocokkan integritas
                nilai aktif di PostgreSQL secara langsung.
              </p>
            </div>
          </div>

          <form
            onSubmit={handleSubmit}
            className="mt-5 grid grid-cols-1 gap-3 md:grid-cols-12"
          >
            <div className="md:col-span-5">
              <label className="block text-[11px] font-bold uppercase tracking-wider text-slate-500">
                ID Dokumen Transkrip (Job UUID)
              </label>
              <input
                type="text"
                value={jobInput}
                onChange={(e) => setJobInput(e.target.value)}
                placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
                className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 font-mono text-xs text-slate-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20"
              />
            </div>
            <div className="md:col-span-5">
              <label className="block text-[11px] font-bold uppercase tracking-wider text-slate-500">
                Signature Ed25519 Base64 (Opsional dari QR)
              </label>
              <input
                type="text"
                value={sigInput}
                onChange={(e) => setSigInput(e.target.value)}
                placeholder="Otomatis terisi dari tautan QR Code..."
                className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3.5 py-2.5 font-mono text-xs text-slate-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20"
              />
            </div>
            <div className="flex items-end md:col-span-2">
              <button
                type="submit"
                disabled={!jobInput.trim() || verifyQuery.isFetching}
                className="inline-flex w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-xs font-bold text-white shadow-xs transition hover:bg-slate-800 disabled:opacity-50"
              >
                {verifyQuery.isFetching ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Search className="h-4 w-4" />
                )}
                Verifikasi
              </button>
            </div>
          </form>
        </section>

        {/* Loading State */}
        {verifyQuery.isLoading && (
          <div className="flex items-center justify-center gap-3 rounded-3xl border border-slate-200 bg-white py-16 text-sm font-medium text-slate-600 shadow-xs">
            <Loader2 className="h-5 w-5 animate-spin text-indigo-600" />
            Memverifikasi tanda tangan Ed25519 &amp; integritas database...
          </div>
        )}

        {/* Error State */}
        {verifyQuery.isError && (
          <div className="rounded-3xl border border-rose-200 bg-rose-50 p-6 text-rose-900 shadow-xs">
            <div className="flex items-start gap-3">
              <AlertOctagon className="mt-0.5 h-6 w-6 shrink-0 text-rose-600" />
              <div>
                <h2 className="text-base font-bold">
                  Dokumen Tidak Ditemukan atau ID Tidak Valid
                </h2>
                <p className="mt-1 text-xs leading-relaxed text-rose-800">
                  {verifyQuery.error instanceof ApiError
                    ? verifyQuery.error.message
                    : "Gagal menghubungi layanan verifikasi publik."}
                </p>
              </div>
            </div>
          </div>
        )}

        {/* Dual Verification Result */}
        {data && (
          <div className="space-y-6">
            {/* Prominent Verdict Banner */}
            <section
              className={`rounded-3xl border p-6 shadow-sm ${
                data.verification_status === "VALID"
                  ? "border-emerald-200 bg-gradient-to-br from-emerald-50 via-white to-emerald-50/40"
                  : data.verification_status === "TAMPERED_OR_OUTDATED"
                  ? "border-amber-300 bg-gradient-to-br from-amber-50 via-white to-rose-50/60"
                  : data.verification_status === "INVALID_SIGNATURE"
                  ? "border-rose-300 bg-gradient-to-br from-rose-50 via-white to-rose-50/40"
                  : "border-slate-200 bg-white"
              }`}
            >
              <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
                <div className="flex items-start gap-4">
                  <div
                    className={`flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl ${
                      data.verification_status === "VALID"
                        ? "bg-emerald-600 text-white"
                        : data.verification_status === "TAMPERED_OR_OUTDATED"
                        ? "bg-amber-500 text-white"
                        : "bg-rose-600 text-white"
                    }`}
                  >
                    {data.verification_status === "VALID" ? (
                      <ShieldCheck className="h-6 w-6" />
                    ) : data.verification_status === "TAMPERED_OR_OUTDATED" ? (
                      <AlertTriangle className="h-6 w-6" />
                    ) : (
                      <ShieldAlert className="h-6 w-6" />
                    )}
                  </div>
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        className={`rounded-full px-3 py-0.5 text-xs font-extrabold tracking-wide ${
                          data.verification_status === "VALID"
                            ? "bg-emerald-600 text-white"
                            : data.verification_status === "TAMPERED_OR_OUTDATED"
                            ? "bg-amber-600 text-white"
                            : "bg-rose-600 text-white"
                        }`}
                      >
                        {data.verification_status}
                      </span>
                      <span className="rounded-md bg-slate-900/5 px-2 py-0.5 font-mono text-[11px] font-semibold text-slate-700">
                        {data.tenant_name} ({data.tenant_code})
                      </span>
                    </div>
                    <h2 className="mt-2 text-lg font-bold text-slate-900">
                      {data.verification_status === "VALID"
                        ? "Transkrip Asli & Terverifikasi Ganda"
                        : data.verification_status === "TAMPERED_OR_OUTDATED"
                        ? "Peringatan: Ketidakcocokan Integritas Data Live!"
                        : data.verification_status === "INVALID_SIGNATURE"
                        ? "Tanda Tangan Kriptografi Ed25519 Ditolak!"
                        : "Transkrip Belum Siap Diverifikasi"}
                    </h2>
                    <p className="mt-1 text-xs leading-relaxed text-slate-700 sm:text-sm">
                      {data.message}
                    </p>
                  </div>
                </div>

                {data.job_status === "COMPLETED" && (
                  <button
                    type="button"
                    onClick={() => toggleTamperedSig(data)}
                    className={`inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-semibold transition ${
                      activeSig === "TAMPERED_INVALID_ED25519_SIGNATURE"
                        ? "border-emerald-300 bg-emerald-600 text-white hover:bg-emerald-700"
                        : "border-rose-200 bg-white text-rose-700 hover:bg-rose-50"
                    }`}
                  >
                    <AlertTriangle className="h-3.5 w-3.5" />
                    {activeSig === "TAMPERED_INVALID_ED25519_SIGNATURE"
                      ? "Pulihkan Signature Asli"
                      : "Uji Signature Palsu"}
                  </button>
                )}
              </div>

              {/* Dual Verification Breakdown Cards */}
              <div className="mt-6 grid grid-cols-1 gap-4 md:grid-cols-2">
                <div className="rounded-2xl border border-slate-200/90 bg-white p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2 text-xs font-bold text-slate-900">
                      <KeyRound className="h-4 w-4 text-indigo-600" />
                      Check 1: Tanda Tangan Ed25519
                    </span>
                    {data.signature_valid ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-bold text-emerald-700">
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        VALID
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-bold text-rose-700">
                        <XCircle className="h-3.5 w-3.5" />
                        GAGAL
                      </span>
                    )}
                  </div>
                  <dl className="mt-3 space-y-2 text-[11px]">
                    <div>
                      <dt className="font-semibold text-slate-500">
                        SHA-256 Snapshot Hash
                      </dt>
                      <dd className="mt-0.5 break-all rounded-lg bg-slate-50 px-2.5 py-1.5 font-mono text-[10px] text-slate-700">
                        {data.snapshot_payload_hash || "-"}
                      </dd>
                    </div>
                    <div>
                      <dt className="font-semibold text-slate-500">
                        Tenant Public Key (Ed25519 Base64)
                      </dt>
                      <dd className="mt-0.5 break-all rounded-lg bg-slate-50 px-2.5 py-1.5 font-mono text-[10px] text-slate-700">
                        {data.public_key_ed25519}
                      </dd>
                    </div>
                  </dl>
                </div>

                <div className="rounded-2xl border border-slate-200/90 bg-white p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2 text-xs font-bold text-slate-900">
                      <Database className="h-4 w-4 text-emerald-600" />
                      Check 2: Live Database Tamper Check
                    </span>
                    {data.live_integrity_match ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-bold text-emerald-700">
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        COCOK 100%
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-bold text-rose-700">
                        <AlertTriangle className="h-3.5 w-3.5" />
                        BERBEDA / TAMPERED
                      </span>
                    )}
                  </div>
                  <dl className="mt-3 space-y-2 text-[11px]">
                    <div>
                      <dt className="font-semibold text-slate-500">
                        Live SHA-256 Hash (Tabel <code>grades</code> Saat Ini)
                      </dt>
                      <dd
                        className={`mt-0.5 break-all rounded-lg px-2.5 py-1.5 font-mono text-[10px] ${
                          data.live_integrity_match
                            ? "bg-emerald-50 text-emerald-900"
                            : "bg-rose-50 font-bold text-rose-900"
                        }`}
                      >
                        {data.live_payload_hash || "-"}
                      </dd>
                    </div>
                    <div className="flex items-center justify-between pt-1 text-[11px] text-slate-500">
                      <span>
                        Diterbitkan:{" "}
                        {data.issued_at
                          ? new Date(data.issued_at).toLocaleString("id-ID")
                          : "-"}
                      </span>
                      <span>
                        Diperiksa:{" "}
                        {new Date(data.verified_at).toLocaleTimeString("id-ID")}
                      </span>
                    </div>
                  </dl>
                </div>
              </div>
            </section>

            {/* Signed Canonical Transcript Detail */}
            {data.canonical_payload && (
              <section className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white shadow-xs">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-6 py-4">
                  <div>
                    <h3 className="text-sm font-bold text-slate-900">
                      Rincian Transkrip Kanonis Tertanda Tangan
                    </h3>
                    <p className="text-xs text-slate-500">
                      {data.canonical_payload.student_name} · NIM{" "}
                      <span className="font-mono font-semibold text-slate-700">
                        {data.canonical_payload.nim || "-"}
                      </span>
                    </p>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className="rounded-xl bg-slate-100 px-3 py-1.5 text-xs font-bold text-slate-800">
                      {data.canonical_payload.total_credits} SKS
                    </span>
                    <span className="rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-bold text-white">
                      IPK {data.canonical_payload.gpa.toFixed(2)}
                    </span>
                  </div>
                </div>

                <div className="overflow-x-auto">
                  <table className="min-w-full divide-y divide-slate-200/80 text-left text-sm">
                    <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                      <tr>
                        <th className="px-5 py-3">Kode</th>
                        <th className="px-5 py-3">Mata Kuliah</th>
                        <th className="px-5 py-3 text-center">SKS</th>
                        <th className="px-5 py-3 text-center">
                          Nilai Snapshot (PDF)
                        </th>
                        {!data.live_integrity_match && data.live_payload && (
                          <th className="px-5 py-3 text-center text-rose-700">
                            Nilai Live Database
                          </th>
                        )}
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {data.canonical_payload.courses.map((c) => {
                        const liveMatchCourse = data.live_payload?.courses.find(
                          (lc) => lc.course_code === c.course_code
                        );
                        const changed =
                          !data.live_integrity_match &&
                          (!liveMatchCourse ||
                            liveMatchCourse.letter_grade !== c.letter_grade ||
                            liveMatchCourse.grade_point !== c.grade_point);
                        return (
                          <tr
                            key={c.course_code}
                            className={changed ? "bg-rose-50/70" : ""}
                          >
                            <td className="px-5 py-3.5 font-mono text-xs font-bold text-slate-900">
                              {c.course_code}
                            </td>
                            <td className="px-5 py-3.5 font-medium text-slate-900">
                              {c.course_name}
                            </td>
                            <td className="px-5 py-3.5 text-center tabular-nums text-slate-600">
                              {c.credits}
                            </td>
                            <td className="px-5 py-3.5 text-center">
                              <span className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-0.5 text-xs font-bold text-slate-900">
                                {c.letter_grade} ({c.grade_point.toFixed(2)})
                              </span>
                            </td>
                            {!data.live_integrity_match && data.live_payload && (
                              <td className="px-5 py-3.5 text-center">
                                {liveMatchCourse ? (
                                  <span
                                    className={`rounded-lg border px-2.5 py-0.5 text-xs font-bold ${
                                      changed
                                        ? "border-rose-300 bg-rose-100 text-rose-800"
                                        : "border-emerald-200 bg-emerald-50 text-emerald-800"
                                    }`}
                                  >
                                    {liveMatchCourse.letter_grade} (
                                    {liveMatchCourse.grade_point.toFixed(2)})
                                  </span>
                                ) : (
                                  <span className="rounded-lg bg-rose-100 px-2 py-0.5 text-xs font-bold text-rose-700">
                                    Hilang / Diubah
                                  </span>
                                )}
                              </td>
                            )}
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>

                {!data.live_integrity_match &&
                  data.live_payload &&
                  data.live_payload.courses.length !==
                    data.canonical_payload.courses.length && (
                    <div className="border-t border-amber-200 bg-amber-50 px-6 py-3 text-xs text-amber-900">
                      <strong>Catatan Selisih Live Database:</strong> Database
                      aktif saat ini memiliki{" "}
                      <strong>
                        {data.live_payload.courses.length} mata kuliah terkunci
                      </strong>{" "}
                      (IPK live {data.live_payload.gpa.toFixed(2)}), sedangkan
                      snapshot PDF memuat{" "}
                      <strong>
                        {data.canonical_payload.courses.length} mata kuliah
                      </strong>{" "}
                      (IPK snapshot {data.canonical_payload.gpa.toFixed(2)}).
                    </div>
                  )}
              </section>
            )}

            {/* Signature Footnote */}
            <div className="flex items-center gap-2 px-2 text-[11px] text-slate-500">
              <Fingerprint className="h-3.5 w-3.5 shrink-0 text-slate-400" />
              <span className="truncate font-mono">
                Signature: {data.signature_used}
              </span>
            </div>
          </div>
        )}
      </main>
    </div>
  );
}
