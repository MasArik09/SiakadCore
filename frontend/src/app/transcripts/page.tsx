"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Award,
  Download,
  ExternalLink,
  FileCheck2,
  Fingerprint,
  KeyRound,
  Loader2,
  QrCode,
  RefreshCw,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  FeedbackAlert,
  RoleSwitchBanner,
  StatCard,
  TableSkeleton,
} from "@/components/ui";
import {
  ApiError,
  downloadTranscriptPDF,
  fetchGrades,
  fetchTranscripts,
  generateTranscript,
} from "@/lib/api";
import { formatTranscriptStatus, getCampusTheme } from "@/lib/theme";
import type { AuthSession, TranscriptJob } from "@/lib/types";

function TranscriptsContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const isStudent = session.user.role === "mahasiswa";

  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const transcriptsQuery = useQuery({
    queryKey: ["transcripts", session.tenant.id, session.user.id],
    queryFn: () => fetchTranscripts(session),
    refetchInterval: (query) => {
      const list = query.state.data as TranscriptJob[] | undefined;
      if (list?.some((j) => j.status === "PROCESSING")) {
        return 1500;
      }
      return false;
    },
  });

  const gradesQuery = useQuery({
    queryKey: ["grades", session.tenant.id, session.user.id, session.user.role],
    queryFn: () => fetchGrades(session),
  });

  const generateMutation = useMutation({
    mutationFn: () => generateTranscript(session),
    onSuccess: (job) => {
      queryClient.invalidateQueries({ queryKey: ["transcripts"] });
      setFeedback({
        type: "success",
        text: `Permintaan cetak transkrip (Job ${job.id.slice(
          0,
          8
        )}) berhasil masuk antrean Asynq Worker (202 Accepted). Status akan otomatis diperbarui saat PDF siap diunduh.`,
      });
    },
    onError: (err) => {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? err.message
            : "Gagal mengantrekan cetak transkrip.",
      });
    },
  });

  const lockedSummary = useMemo(() => {
    const locked = (gradesQuery.data || []).filter(
      (g) => g.status === "LOCKED_ACADEMIC"
    );
    let credits = 0;
    let weighted = 0;
    for (const g of locked) {
      if (g.grade_point !== null) {
        credits += g.credits;
        weighted += g.credits * g.grade_point;
      }
    }
    return {
      count: locked.length,
      credits,
      gpa: credits > 0 ? weighted / credits : 0,
    };
  }, [gradesQuery.data]);

  async function handleDownload(job: TranscriptJob) {
    setDownloadingId(job.id);
    try {
      const nim = job.student_nim || session.user.nim || "student";
      await downloadTranscriptPDF(
        session,
        job.id,
        `Transkrip-${nim}-${job.id.slice(0, 8)}.pdf`
      );
    } catch (err) {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? err.message
            : "Gagal mengunduh berkas PDF transkrip.",
      });
    } finally {
      setDownloadingId(null);
    }
  }

  const jobs = transcriptsQuery.data || [];

  return (
    <div className="space-y-6">
      {/* Hero Banner */}
      <div
        className={`rounded-3xl bg-gradient-to-br p-6 text-white shadow-lg ${theme.heroGradient}`}
      >
        <div className="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
          <div className="max-w-2xl">
            <div className="inline-flex items-center gap-2 rounded-full bg-white/12 px-3 py-1 text-xs font-semibold text-white/90">
              <KeyRound className="h-3.5 w-3.5 text-emerald-300" />
              Asynq Worker + Ed25519 Digital Signature + Dual Tamper Detection
            </div>
            <h2 className="mt-3 text-xl font-bold tracking-tight sm:text-2xl">
              Penerbitan Transkrip PDF Bertanda Tangan Kriptografi
            </h2>
            <p className="mt-1.5 text-xs leading-relaxed text-white/75 sm:text-sm">
              Setiap permintaan cetak memicu <em>background job</em> Redis{" "}
              <code className="rounded bg-white/10 px-1">Asynq</code> yang
              menyusun snapshot JSON kanonis terurut dari nilai{" "}
              <code className="rounded bg-white/10 px-1">LOCKED_ACADEMIC</code>,
              menandatangani SHA-256 hash memakai kunci privat{" "}
              <strong>Ed25519</strong> kampus (terenkripsi AES-256-GCM), dan
              menanamkan QR Code verifikasi publik ke dalam PDF.
            </p>
          </div>

          {isStudent && (
            <button
              type="button"
              disabled={generateMutation.isPending}
              onClick={() => generateMutation.mutate()}
              className="inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-2xl bg-white px-5 py-3.5 text-sm font-bold text-slate-900 shadow-md transition hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {generateMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Sparkles className="h-4 w-4 text-indigo-600" />
              )}
              Cetak Transkrip PDF Sekarang
            </button>
          )}
        </div>
      </div>

      {!isStudent && (
        <RoleSwitchBanner
          session={session}
          targetRole="mahasiswa"
          title="Mode Pemantauan Institusi"
          description="Penerbitan transkrip baru dilakukan dari akun Mahasiswa. Anda dapat beralih ke Mahasiswa untuk mencoba pencetakan asinkron, atau memeriksa riwayat dokumen yang telah diterbitkan di kampus ini."
        />
      )}

      {feedback && (
        <FeedbackAlert
          type={feedback.type}
          text={feedback.text}
          onClose={() => setFeedback(null)}
        />
      )}

      {/* KPI Summary */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <StatCard
          label="Mata Kuliah Terkunci"
          value={lockedSummary.count}
          hint="Berstatus LOCKED_ACADEMIC"
          icon={<Award className="h-5 w-5" />}
        />
        <StatCard
          label="IPK & SKS Terkunci"
          value={`${lockedSummary.gpa.toFixed(2)} / 4.00`}
          hint={`Total ${lockedSummary.credits} SKS terkunci`}
          tone="emerald"
          icon={<ShieldCheck className="h-5 w-5" />}
        />
        <StatCard
          label="Riwayat Dokumen PDF"
          value={jobs.length}
          hint="Tersimpan di shared volume transcripts_data"
          tone="accent"
          icon={<FileCheck2 className="h-5 w-5" />}
        />
      </div>

      {/* Transcript Jobs Table */}
      <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-6 py-4">
          <div>
            <h3 className="text-sm font-bold text-slate-900">
              Riwayat Penerbitan Transkrip PDF
            </h3>
            <p className="text-xs text-slate-500">
              Status job otomatis melakukan polling hingga worker selesai
              menandatangani PDF.
            </p>
          </div>
          <button
            type="button"
            onClick={() =>
              queryClient.invalidateQueries({ queryKey: ["transcripts"] })
            }
            className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-600 transition hover:bg-slate-50"
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${
                transcriptsQuery.isFetching ? "animate-spin" : ""
              }`}
            />
            Segarkan
          </button>
        </div>

        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-200/80 text-left text-sm">
            <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-5 py-3.5">Job & Waktu</th>
                <th className="px-5 py-3.5">Snapshot Akademik</th>
                <th className="px-5 py-3.5">Bukti Kriptografi (SHA-256 / Ed25519)</th>
                <th className="px-5 py-3.5">Status</th>
                <th className="px-5 py-3.5 text-right">Unduh & Verifikasi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 bg-white">
              {transcriptsQuery.isLoading ? (
                <TableSkeleton rows={3} cols={5} />
              ) : jobs.length === 0 ? (
                <tr>
                  <td
                    colSpan={5}
                    className="px-5 py-12 text-center text-sm text-slate-500"
                  >
                    Belum ada transkrip yang dicetak.{" "}
                    {isStudent &&
                      'Klik tombol "Cetak Transkrip PDF Sekarang" di atas untuk memulai pipeline Asynq + Ed25519.'}
                  </td>
                </tr>
              ) : (
                jobs.map((job) => {
                  const st = formatTranscriptStatus(job.status);
                  const verifyPath = job.signature_ed25519
                    ? `/verify/${job.id}?sig=${encodeURIComponent(
                        job.signature_ed25519
                      )}`
                    : `/verify/${job.id}`;
                  const badSigPath = `/verify/${job.id}?sig=TAMPERED_INVALID_ED25519_SIGNATURE`;

                  return (
                    <tr key={job.id} className="hover:bg-slate-50/60">
                      <td className="px-5 py-4 align-top">
                        <p className="font-mono text-xs font-bold text-slate-900">
                          {job.id.slice(0, 8)}...{job.id.slice(-4)}
                        </p>
                        {job.student_name && (
                          <p className="mt-0.5 text-xs font-medium text-slate-700">
                            {job.student_name}
                          </p>
                        )}
                        <p className="mt-1 text-[11px] text-slate-400">
                          {new Date(job.created_at).toLocaleString("id-ID")}
                        </p>
                      </td>

                      <td className="px-5 py-4 align-top">
                        {job.canonical_payload ? (
                          <div>
                            <p className="text-sm font-bold text-slate-900 tabular-nums">
                              IPK {job.canonical_payload.gpa.toFixed(2)} ·{" "}
                              {job.canonical_payload.total_credits} SKS
                            </p>
                            <p className="mt-0.5 text-xs text-slate-500">
                              {job.canonical_payload.courses.length} mata kuliah
                              terkunci
                            </p>
                          </div>
                        ) : (
                          <span className="text-xs text-slate-400">
                            Menunggu snapshot worker...
                          </span>
                        )}
                      </td>

                      <td className="px-5 py-4 align-top">
                        {job.payload_hash ? (
                          <div className="space-y-1 font-mono text-[10px] text-slate-600">
                            <p className="flex items-center gap-1.5">
                              <Fingerprint className="h-3.5 w-3.5 text-indigo-500" />
                              SHA-256: {job.payload_hash.slice(0, 18)}...
                            </p>
                            {job.signature_ed25519 && (
                              <p className="text-slate-500">
                                Ed25519: {job.signature_ed25519.slice(0, 22)}...
                              </p>
                            )}
                          </div>
                        ) : job.error_message ? (
                          <p className="text-xs text-rose-600">
                            {job.error_message}
                          </p>
                        ) : (
                          <span className="text-xs text-slate-400">
                            Menandatangani...
                          </span>
                        )}
                      </td>

                      <td className="px-5 py-4 align-top">
                        <span
                          className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-semibold ${st.badgeClass}`}
                        >
                          {job.status === "PROCESSING" ? (
                            <Loader2 className="h-3 w-3 animate-spin" />
                          ) : (
                            <span
                              className={`h-1.5 w-1.5 rounded-full ${st.dotClass}`}
                            />
                          )}
                          {st.label}
                        </span>
                      </td>

                      <td className="px-5 py-4 align-top text-right">
                        {job.status === "COMPLETED" ? (
                          <div className="flex flex-wrap justify-end gap-2">
                            <button
                              type="button"
                              disabled={downloadingId === job.id}
                              onClick={() => handleDownload(job)}
                              className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-semibold text-white shadow-xs transition disabled:opacity-50 ${theme.solidBg} ${theme.solidHover}`}
                            >
                              {downloadingId === job.id ? (
                                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                              ) : (
                                <Download className="h-3.5 w-3.5" />
                              )}
                              Unduh PDF
                            </button>
                            <Link
                              href={verifyPath}
                              className="inline-flex items-center gap-1.5 rounded-xl border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800 transition hover:bg-emerald-100"
                            >
                              <QrCode className="h-3.5 w-3.5" />
                              Verifikasi Asli
                              <ExternalLink className="h-3 w-3" />
                            </Link>
                            <Link
                              href={badSigPath}
                              title="Uji penolakan tanda tangan Ed25519 palsu"
                              className="inline-flex items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-100"
                            >
                              <AlertTriangle className="h-3.5 w-3.5" />
                              Uji Sig Palsu
                            </Link>
                          </div>
                        ) : (
                          <span className="text-xs text-slate-400">
                            {job.status === "PROCESSING"
                              ? "Sedang diproses..."
                              : "Tidak tersedia"}
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

export default function TranscriptsPage() {
  return (
    <AppShell
      title="Transkrip QR Ed25519"
      subtitle="Pencetakan PDF asinkron via Redis Asynq, tanda tangan digital Ed25519, dan verifikasi keaslian publik"
    >
      {(session) => <TranscriptsContent session={session} />}
    </AppShell>
  );
}
