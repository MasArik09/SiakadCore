"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Award,
  CheckCircle2,
  ClipboardEdit,
  FileCheck2,
  History,
  Loader2,
  Lock,
  RotateCcw,
  Save,
  Send,
  ShieldCheck,
  XCircle,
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
  fetchAuditLogs,
  fetchGrades,
  transitionGrade,
} from "@/lib/api";
import {
  formatGradeStatus,
  formatRole,
  getCampusTheme,
  previewLetterGrade,
} from "@/lib/theme";
import type { AuthSession, Grade, GradeStatus } from "@/lib/types";

type GradesTab = "grades" | "audit";

function GradeStatusPill({ status }: { status: GradeStatus }) {
  const cfg = formatGradeStatus(status);
  return (
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-semibold ${cfg.badgeClass}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${cfg.dotClass}`} />
      {cfg.label}
    </span>
  );
}

function formatActionLabel(action: string): string {
  switch (action) {
    case "GRADE_SAVE_DRAFT":
      return "Simpan Draft";
    case "GRADE_SUBMITTED":
      return "Ajukan Nilai";
    case "GRADE_RETURNED_TO_DRAFT":
      return "Kembalikan ke Draft";
    case "GRADE_APPROVED_PRODI":
      return "Disetujui Prodi";
    case "GRADE_RETURNED_TO_SUBMITTED":
      return "Kembalikan ke Prodi";
    case "GRADE_LOCKED_ACADEMIC":
      return "Kunci Akademik";
    case "GRADE_REVISION_REQUESTED":
      return "Ajukan Revisi";
    case "GRADE_REVISION_APPROVED":
      return "Revisi Disetujui";
    case "GRADE_REVISION_REJECTED":
      return "Revisi Ditolak";
    default:
      return action;
  }
}

function GradesContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const role = session.user.role;
  const canViewAudit =
    role === "admin_kampus" || role === "admin_prodi" || role === "super_admin";
  const isDosen = role === "dosen";
  const isProdi = role === "admin_prodi";
  const isCampusAdmin = role === "admin_kampus" || role === "super_admin";
  const isStudent = role === "mahasiswa";

  const [activeTab, setActiveTab] = useState<GradesTab>("grades");
  const [scoreInputs, setScoreInputs] = useState<Record<string, string>>({});
  const [revisionModalGrade, setRevisionModalGrade] = useState<Grade | null>(
    null
  );
  const [revisionReason, setRevisionReason] = useState("");
  const [resolveModalGrade, setResolveModalGrade] = useState<Grade | null>(
    null
  );
  const [resolveScore, setResolveScore] = useState("");
  const [resolveNote, setResolveNote] = useState("");
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const gradesQuery = useQuery({
    queryKey: ["grades", session.tenant.id, session.user.id, role],
    queryFn: () => fetchGrades(session),
  });

  const auditQuery = useQuery({
    queryKey: ["audit-logs", session.tenant.id],
    queryFn: () => fetchAuditLogs(session, "grade"),
    enabled: canViewAudit,
  });

  const transitionMutation = useMutation({
    mutationFn: (vars: {
      gradeId: string;
      target_status: GradeStatus;
      numeric_score?: number;
      revision_reason?: string;
    }) =>
      transitionGrade(session, vars.gradeId, {
        target_status: vars.target_status,
        numeric_score: vars.numeric_score,
        revision_reason: vars.revision_reason,
      }),
    onSuccess: (updated) => {
      queryClient.invalidateQueries({ queryKey: ["grades"] });
      queryClient.invalidateQueries({ queryKey: ["audit-logs"] });
      queryClient.invalidateQueries({ queryKey: ["completed-courses"] });
      setRevisionModalGrade(null);
      setRevisionReason("");
      setResolveModalGrade(null);
      setResolveScore("");
      setResolveNote("");
      const statusInfo = formatGradeStatus(updated.status);
      setFeedback({
        type: "success",
        text: `Nilai ${updated.course_code} (${updated.student_name}) berhasil bertransisi ke status "${statusInfo.label}". Rekaman immutable audit log tercatat otomatis.`,
      });
    },
    onError: (err) => {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? err.message
            : "Gagal memperbarui status nilai.",
      });
    },
  });

  const grades = gradesQuery.data || [];

  const stats = useMemo(() => {
    let draft = 0;
    let submitted = 0;
    let approved = 0;
    let locked = 0;
    let revision = 0;
    let lockedCredits = 0;
    let weightedGP = 0;

    for (const g of grades) {
      if (g.status === "DRAFT") draft++;
      else if (g.status === "SUBMITTED") submitted++;
      else if (g.status === "APPROVED_PRODI") approved++;
      else if (g.status === "LOCKED_ACADEMIC") {
        locked++;
        if (g.grade_point !== null) {
          lockedCredits += g.credits;
          weightedGP += g.credits * g.grade_point;
        }
      } else if (g.status === "GRADE_REVISION_REQUEST") revision++;
    }

    return {
      total: grades.length,
      inProgress: draft + submitted + approved,
      locked,
      revision,
      gpa: lockedCredits > 0 ? weightedGP / lockedCredits : 0,
      lockedCredits,
    };
  }, [grades]);

  function getScoreValue(g: Grade): string {
    if (scoreInputs[g.id] !== undefined) return scoreInputs[g.id];
    return g.numeric_score !== null ? String(g.numeric_score) : "";
  }

  function parseScoreInput(raw: string): number | undefined {
    const trimmed = raw.trim();
    if (!trimmed) return undefined;
    const num = Number(trimmed);
    return Number.isFinite(num) ? num : undefined;
  }

  return (
    <div className="space-y-6">
      {/* State Machine Pipeline Overview */}
      <div
        className={`rounded-3xl bg-gradient-to-br p-6 text-white shadow-lg ${theme.heroGradient}`}
      >
        <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div>
            <div className="inline-flex items-center gap-2 rounded-full bg-white/12 px-3 py-1 text-xs font-semibold text-white/90">
              <ShieldCheck className="h-3.5 w-3.5 text-emerald-300" />
              State Machine Nilai & Immutable Audit Log
            </div>
            <h2 className="mt-3 text-xl font-bold tracking-tight sm:text-2xl">
              {isStudent
                ? "Kartu Hasil Studi (KHS) & Status Penguncian Nilai"
                : "Alur Penilaian Berjenjang & Penguncian Akademik"}
            </h2>
            <p className="mt-1.5 max-w-2xl text-xs leading-relaxed text-white/75 sm:text-sm">
              Setiap transisi status wajib melewati validasi RBAC/ABAC, menulis
              snapshot <code className="rounded bg-white/10 px-1">before/after</code>{" "}
              ke tabel <code className="rounded bg-white/10 px-1">audit_logs</code>{" "}
              ber-trigger immutability, dan otomatis membuka prasyarat DAG KRS saat
              mencapai <code className="rounded bg-white/10 px-1">LOCKED_ACADEMIC</code>.
            </p>
          </div>
          {isStudent && (
            <Link
              href="/transcripts"
              className="inline-flex shrink-0 items-center justify-center gap-2 rounded-xl bg-white px-4 py-2.5 text-xs font-bold text-slate-900 shadow-sm transition hover:bg-slate-100"
            >
              <FileCheck2 className="h-4 w-4" />
              Cetak Transkrip QR Ed25519
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          )}
        </div>

        {/* Visual Pipeline Steps */}
        <div className="mt-5 grid grid-cols-2 gap-2 sm:grid-cols-5">
          {[
            { code: "DRAFT", label: "1. Input Dosen", role: "Dosen" },
            { code: "SUBMITTED", label: "2. Diajukan", role: "Dosen -> Prodi" },
            {
              code: "APPROVED_PRODI",
              label: "3. Disetujui Prodi",
              role: "Admin Prodi",
            },
            {
              code: "LOCKED_ACADEMIC",
              label: "4. Terkunci + DAG Sync",
              role: "Admin Kampus",
            },
            {
              code: "GRADE_REVISION_REQUEST",
              label: "Revisi Pasca-Kunci",
              role: "Alasan Wajib",
            },
          ].map((step) => (
            <div
              key={step.code}
              className="rounded-xl border border-white/12 bg-white/[0.06] px-3 py-2.5"
            >
              <p className="font-mono text-[10px] font-bold text-white/95">
                {step.code}
              </p>
              <p className="mt-0.5 text-xs font-semibold text-white">
                {step.label}
              </p>
              <p className="mt-0.5 text-[10px] text-white/65">{step.role}</p>
            </div>
          ))}
        </div>
      </div>

      {/* KPI Cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label="Total Rekaman Nilai"
          value={stats.total}
          hint="Dari KRS berstatus APPROVED"
          icon={<Award className="h-5 w-5" />}
        />
        <StatCard
          label="Menunggu Proses"
          value={stats.inProgress}
          hint="DRAFT / SUBMITTED / APPROVED_PRODI"
          tone="amber"
          icon={<ClipboardEdit className="h-5 w-5" />}
        />
        <StatCard
          label="Terkunci (LOCKED)"
          value={stats.locked}
          hint={
            isStudent
              ? `IPK Terkunci: ${stats.gpa.toFixed(2)} (${stats.lockedCredits} SKS)`
              : "Tersinkron ke DAG & Transkrip PDF"
          }
          tone="emerald"
          icon={<Lock className="h-5 w-5" />}
        />
        <StatCard
          label="Permintaan Revisi"
          value={stats.revision}
          hint={
            canViewAudit
              ? `${auditQuery.data?.length ?? 0} jejak immutable audit log`
              : "Perlu resolusi Admin Kampus"
          }
          tone="accent"
          icon={<History className="h-5 w-5" />}
        />
      </div>

      {feedback && (
        <FeedbackAlert
          type={feedback.type}
          text={feedback.text}
          onClose={() => setFeedback(null)}
        />
      )}

      {/* Helpful Role Context Banner */}
      {isDosen && (
        <RoleSwitchBanner
          session={session}
          targetRole="admin_prodi"
          title="Peran Aktif: Dosen Pengampu (ABAC lecturer_id)"
          description="Anda dapat menginput nilai angka pada kelas yang Anda ampu, mengajukan ke Prodi (SUBMITTED), atau mengajukan revisi pasca-kunci. Beralih ke Admin Prodi untuk menyetujui nilai yang sudah diajukan."
        />
      )}
      {isProdi && (
        <RoleSwitchBanner
          session={session}
          targetRole="admin_kampus"
          title="Peran Aktif: Admin Prodi (ABAC program_study_id)"
          description="Anda dapat menyetujui nilai berstatus SUBMITTED menjadi APPROVED_PRODI atau mengembalikannya ke Draft. Beralih ke Admin Kampus untuk mengunci nilai final (LOCKED_ACADEMIC)."
        />
      )}

      {/* Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-2xl border border-slate-200 bg-white p-1 shadow-2xs">
          <button
            type="button"
            onClick={() => setActiveTab("grades")}
            className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold transition ${
              activeTab === "grades"
                ? `${theme.solidBg} text-white shadow-xs`
                : "text-slate-600 hover:bg-slate-50 hover:text-slate-900"
            }`}
          >
            <Award className="h-3.5 w-3.5" />
            Daftar Penilaian ({grades.length})
          </button>
          {canViewAudit && (
            <button
              type="button"
              onClick={() => setActiveTab("audit")}
              className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold transition ${
                activeTab === "audit"
                  ? `${theme.solidBg} text-white shadow-xs`
                  : "text-slate-600 hover:bg-slate-50 hover:text-slate-900"
              }`}
            >
              <History className="h-3.5 w-3.5" />
              Immutable Audit Log ({auditQuery.data?.length ?? 0})
            </button>
          )}
        </div>
      </div>

      {/* Tab 1: Grades Table */}
      {activeTab === "grades" && (
        <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white shadow-xs">
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-200/80 text-left text-sm">
              <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                <tr>
                  <th className="px-5 py-3.5">Mahasiswa & Semester</th>
                  <th className="px-5 py-3.5">Mata Kuliah</th>
                  <th className="px-5 py-3.5">Nilai Angka / Huruf</th>
                  <th className="px-5 py-3.5">Status</th>
                  {!isStudent && (
                    <th className="px-5 py-3.5 text-right">Aksi State Machine</th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 bg-white">
                {gradesQuery.isLoading ? (
                  <TableSkeleton rows={4} cols={isStudent ? 4 : 5} />
                ) : grades.length === 0 ? (
                  <tr>
                    <td
                      colSpan={isStudent ? 4 : 5}
                      className="px-5 py-12 text-center text-sm text-slate-500"
                    >
                      Belum ada KRS berstatus{" "}
                      <span className="font-semibold text-slate-700">
                        APPROVED
                      </span>{" "}
                      untuk dinilai. Pastikan mahasiswa sudah mengajukan KRS dan
                      disetujui Dosen Wali.
                    </td>
                  </tr>
                ) : (
                  grades.map((g) => {
                    const rawScore = getScoreValue(g);
                    const parsedScore = parseScoreInput(rawScore);
                    const livePreview =
                      parsedScore !== undefined &&
                      parsedScore >= 0 &&
                      parsedScore <= 100
                        ? previewLetterGrade(parsedScore)
                        : null;
                    const busy = transitionMutation.isPending;

                    return (
                      <tr
                        key={g.id}
                        className="transition hover:bg-slate-50/60"
                      >
                        <td className="px-5 py-4 align-top">
                          <p className="font-semibold text-slate-900">
                            {g.student_name}
                          </p>
                          <p className="mt-0.5 font-mono text-xs text-slate-500">
                            {g.student_nim || g.student_email}
                          </p>
                          <span className="mt-1.5 inline-block rounded-md bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
                            {g.term_code}
                          </span>
                        </td>

                        <td className="px-5 py-4 align-top">
                          <div className="flex items-center gap-2">
                            <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-xs font-bold text-white">
                              {g.course_code}
                            </span>
                            <span className="text-xs font-semibold text-slate-500">
                              {g.section_code} · {g.credits} SKS
                            </span>
                          </div>
                          <p className="mt-1 font-medium text-slate-900">
                            {g.course_name}
                          </p>
                          <p className="mt-0.5 text-xs text-slate-500">
                            Pengampu: {g.lecturer_name}
                          </p>
                        </td>

                        <td className="px-5 py-4 align-top">
                          {g.status === "DRAFT" && (isDosen || isCampusAdmin) ? (
                            <div className="flex items-center gap-2">
                              <input
                                type="number"
                                min={0}
                                max={100}
                                step="0.5"
                                value={rawScore}
                                onChange={(e) =>
                                  setScoreInputs((prev) => ({
                                    ...prev,
                                    [g.id]: e.target.value,
                                  }))
                                }
                                placeholder="0-100"
                                className="w-24 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-sm font-semibold text-slate-900 tabular-nums focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20"
                              />
                              {livePreview && (
                                <span className="rounded-lg bg-indigo-50 px-2 py-1 text-xs font-bold text-indigo-700">
                                  {livePreview.letter} ({livePreview.gp.toFixed(2)})
                                </span>
                              )}
                            </div>
                          ) : (
                            <div className="flex items-center gap-2.5">
                              <span className="text-base font-bold text-slate-900 tabular-nums">
                                {g.numeric_score !== null
                                  ? g.numeric_score.toFixed(1)
                                  : "—"}
                              </span>
                              {g.letter_grade && (
                                <span className="rounded-lg border border-slate-200 bg-slate-50 px-2 py-0.5 text-xs font-bold text-slate-800">
                                  {g.letter_grade} ·{" "}
                                  {g.grade_point !== null
                                    ? g.grade_point.toFixed(2)
                                    : "0.00"}
                                </span>
                              )}
                            </div>
                          )}
                          {g.revision_reason && (
                            <p className="mt-1.5 max-w-xs rounded-lg bg-rose-50 px-2.5 py-1 text-[11px] font-medium text-rose-800">
                              Catatan: {g.revision_reason}
                            </p>
                          )}
                        </td>

                        <td className="px-5 py-4 align-top">
                          <GradeStatusPill status={g.status} />
                        </td>

                        {!isStudent && (
                          <td className="px-5 py-4 align-top text-right">
                            <div className="flex flex-wrap justify-end gap-2">
                              {g.status === "DRAFT" &&
                                (isDosen || isCampusAdmin) && (
                                  <>
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() =>
                                        transitionMutation.mutate({
                                          gradeId: g.id,
                                          target_status: "DRAFT",
                                          numeric_score: parsedScore,
                                        })
                                      }
                                      className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50 disabled:opacity-50"
                                    >
                                      <Save className="h-3.5 w-3.5" />
                                      Simpan Draft
                                    </button>
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() =>
                                        transitionMutation.mutate({
                                          gradeId: g.id,
                                          target_status: "SUBMITTED",
                                          numeric_score: parsedScore,
                                        })
                                      }
                                      className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-semibold text-white transition disabled:opacity-50 ${theme.solidBg} ${theme.solidHover}`}
                                    >
                                      <Send className="h-3.5 w-3.5" />
                                      Ajukan Nilai
                                    </button>
                                  </>
                                )}

                              {g.status === "SUBMITTED" &&
                                (isProdi || isCampusAdmin) && (
                                  <>
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() =>
                                        transitionMutation.mutate({
                                          gradeId: g.id,
                                          target_status: "DRAFT",
                                          revision_reason:
                                            "Dikembalikan oleh Prodi untuk koreksi",
                                        })
                                      }
                                      className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50 disabled:opacity-50"
                                    >
                                      <RotateCcw className="h-3.5 w-3.5" />
                                      Kembalikan
                                    </button>
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() =>
                                        transitionMutation.mutate({
                                          gradeId: g.id,
                                          target_status: "APPROVED_PRODI",
                                        })
                                      }
                                      className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-sky-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-sky-700 disabled:opacity-50"
                                    >
                                      <CheckCircle2 className="h-3.5 w-3.5" />
                                      Setujui Prodi
                                    </button>
                                  </>
                                )}

                              {g.status === "APPROVED_PRODI" && isCampusAdmin && (
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() =>
                                    transitionMutation.mutate({
                                      gradeId: g.id,
                                      target_status: "LOCKED_ACADEMIC",
                                    })
                                  }
                                  className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-emerald-700 disabled:opacity-50"
                                >
                                  <Lock className="h-3.5 w-3.5" />
                                  Kunci Akademik
                                </button>
                              )}

                              {g.status === "LOCKED_ACADEMIC" && (
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => {
                                    setRevisionModalGrade(g);
                                    setRevisionReason("");
                                  }}
                                  className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-100 disabled:opacity-50"
                                >
                                  <AlertTriangle className="h-3.5 w-3.5" />
                                  Ajukan Revisi
                                </button>
                              )}

                              {g.status === "GRADE_REVISION_REQUEST" &&
                                isCampusAdmin && (
                                  <button
                                    type="button"
                                    disabled={busy}
                                    onClick={() => {
                                      setResolveModalGrade(g);
                                      setResolveScore(
                                        g.numeric_score !== null
                                          ? String(g.numeric_score)
                                          : ""
                                      );
                                      setResolveNote("");
                                    }}
                                    className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-slate-900 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-slate-800 disabled:opacity-50"
                                  >
                                    <CheckCircle2 className="h-3.5 w-3.5" />
                                    Putuskan Revisi
                                  </button>
                                )}

                              {g.status === "SUBMITTED" && isDosen && (
                                <span className="text-xs italic text-slate-400">
                                  Menunggu Admin Prodi
                                </span>
                              )}
                              {g.status === "APPROVED_PRODI" && !isCampusAdmin && (
                                <span className="text-xs italic text-slate-400">
                                  Menunggu Kunci Admin Kampus
                                </span>
                              )}
                              {g.status === "GRADE_REVISION_REQUEST" &&
                                !isCampusAdmin && (
                                  <span className="text-xs italic text-rose-500">
                                    Menunggu Keputusan Admin Kampus
                                  </span>
                                )}
                            </div>
                          </td>
                        )}
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Tab 2: Immutable Audit Logs */}
      {activeTab === "audit" && canViewAudit && (
        <div className="space-y-4">
          <div className="flex items-center justify-between rounded-2xl border border-emerald-200 bg-emerald-50/70 px-4 py-3 text-xs text-emerald-900">
            <span className="inline-flex items-center gap-2 font-semibold">
              <ShieldCheck className="h-4 w-4 text-emerald-600" />
              Database-Enforced Immutability: Role aplikasi hanya memiliki izin{" "}
              <code>SELECT, INSERT</code> + trigger PostgreSQL{" "}
              <code>prevent_append_only_mutation()</code>.
            </span>
          </div>

          <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white shadow-xs">
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-slate-200/80 text-left text-xs">
                <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  <tr>
                    <th className="px-5 py-3.5">Waktu & Aktor</th>
                    <th className="px-5 py-3.5">Aksi</th>
                    <th className="px-5 py-3.5">Before State (JSONB)</th>
                    <th className="px-5 py-3.5">After State (JSONB)</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {auditQuery.isLoading ? (
                    <TableSkeleton rows={4} cols={4} />
                  ) : !auditQuery.data || auditQuery.data.length === 0 ? (
                    <tr>
                      <td
                        colSpan={4}
                        className="px-5 py-10 text-center text-sm text-slate-500"
                      >
                        Belum ada riwayat audit log.
                      </td>
                    </tr>
                  ) : (
                    auditQuery.data.map((log) => (
                      <tr key={log.id} className="hover:bg-slate-50/50">
                        <td className="px-5 py-3.5 align-top">
                          <p className="font-semibold text-slate-900">
                            {log.actor_name}
                          </p>
                          <p className="text-[11px] text-slate-500">
                            {formatRole(log.actor_role)}
                            {log.ip_address ? ` · ${log.ip_address}` : ""}
                          </p>
                          <p className="mt-1 font-mono text-[10px] text-slate-400">
                            {new Date(log.created_at).toLocaleString("id-ID")}
                          </p>
                        </td>
                        <td className="px-5 py-3.5 align-top">
                          <span className="inline-block rounded-lg border border-slate-200 bg-slate-100 px-2.5 py-1 font-semibold text-slate-800">
                            {formatActionLabel(log.action)}
                          </span>
                          <p className="mt-1 font-mono text-[10px] text-slate-400">
                            {log.entity_type}:{log.entity_id.slice(0, 8)}
                          </p>
                        </td>
                        <td className="px-5 py-3.5 align-top">
                          <pre className="max-w-xs overflow-x-auto rounded-xl bg-slate-50 p-2.5 font-mono text-[10px] leading-relaxed text-slate-700">
                            {JSON.stringify(log.before_state ?? {}, null, 2)}
                          </pre>
                        </td>
                        <td className="px-5 py-3.5 align-top">
                          <pre className="max-w-xs overflow-x-auto rounded-xl bg-emerald-50/60 p-2.5 font-mono text-[10px] leading-relaxed text-emerald-950">
                            {JSON.stringify(log.after_state ?? {}, null, 2)}
                          </pre>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* Modal: Request Post-Lock Grade Revision */}
      {revisionModalGrade && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4 backdrop-blur-xs"
          onClick={() => setRevisionModalGrade(null)}
        >
          <div
            className="w-full max-w-lg rounded-3xl border border-slate-200 bg-white p-6 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-base font-bold text-slate-900">
              Ajukan Revisi Nilai Pasca-Kunci
            </h3>
            <p className="mt-1 text-xs text-slate-500">
              Mata Kuliah{" "}
              <strong>
                {revisionModalGrade.course_code} —{" "}
                {revisionModalGrade.course_name}
              </strong>{" "}
              ({revisionModalGrade.student_name}). Status akan berpindah ke{" "}
              <code>GRADE_REVISION_REQUEST</code> dan dicatat permanen di audit
              log.
            </p>
            <div className="mt-4">
              <label className="block text-xs font-semibold text-slate-700">
                Alasan Revisi (Wajib)
              </label>
              <textarea
                rows={3}
                value={revisionReason}
                onChange={(e) => setRevisionReason(e.target.value)}
                placeholder="Contoh: Koreksi rekap nilai ujian akhir susulan sesuai berita acara prodi"
                className="mt-1.5 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20"
              />
            </div>
            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setRevisionModalGrade(null)}
                className="cursor-pointer rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-600 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={
                  !revisionReason.trim() || transitionMutation.isPending
                }
                onClick={() =>
                  transitionMutation.mutate({
                    gradeId: revisionModalGrade.id,
                    target_status: "GRADE_REVISION_REQUEST",
                    revision_reason: revisionReason.trim(),
                  })
                }
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-700 disabled:opacity-50"
              >
                {transitionMutation.isPending && (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                )}
                Kirim Permintaan Revisi
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modal: Resolve Revision Request (Admin Kampus) */}
      {resolveModalGrade && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4 backdrop-blur-xs"
          onClick={() => setResolveModalGrade(null)}
        >
          <div
            className="w-full max-w-lg rounded-3xl border border-slate-200 bg-white p-6 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-base font-bold text-slate-900">
              Keputusan Revisi Nilai Pasca-Kunci
            </h3>
            <p className="mt-1 text-xs text-slate-500">
              {resolveModalGrade.course_code} · {resolveModalGrade.student_name}
            </p>
            <div className="mt-3 rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-900">
              <strong>Alasan Pengajuan:</strong>{" "}
              {resolveModalGrade.revision_reason || "-"}
            </div>
            <div className="mt-4 space-y-3">
              <div>
                <label className="block text-xs font-semibold text-slate-700">
                  Nilai Angka Baru (0–100) untuk Menyetujui Revisi
                </label>
                <div className="mt-1.5 flex items-center gap-3">
                  <input
                    type="number"
                    min={0}
                    max={100}
                    step="0.5"
                    value={resolveScore}
                    onChange={(e) => setResolveScore(e.target.value)}
                    className="w-32 rounded-xl border border-slate-300 px-3 py-2 text-sm font-bold text-slate-900 tabular-nums focus:border-indigo-500 focus:outline-none"
                  />
                  {parseScoreInput(resolveScore) !== undefined && (
                    <span className="rounded-lg bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-700">
                      {previewLetterGrade(parseScoreInput(resolveScore)!).letter}{" "}
                      (
                      {previewLetterGrade(
                        parseScoreInput(resolveScore)!
                      ).gp.toFixed(2)}
                      )
                    </span>
                  )}
                </div>
              </div>
              <div>
                <label className="block text-xs font-semibold text-slate-700">
                  Catatan Keputusan (Opsional)
                </label>
                <input
                  type="text"
                  value={resolveNote}
                  onChange={(e) => setResolveNote(e.target.value)}
                  placeholder="Contoh: Disetujui berdasarkan berita acara revisi nilai"
                  className="mt-1.5 w-full rounded-xl border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-indigo-500 focus:outline-none"
                />
              </div>
            </div>

            <div className="mt-5 flex flex-wrap justify-end gap-2">
              <button
                type="button"
                onClick={() => setResolveModalGrade(null)}
                className="cursor-pointer rounded-xl border border-slate-200 px-3.5 py-2 text-xs font-semibold text-slate-600 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={transitionMutation.isPending}
                onClick={() =>
                  transitionMutation.mutate({
                    gradeId: resolveModalGrade.id,
                    target_status: "LOCKED_ACADEMIC",
                    revision_reason:
                      resolveNote.trim() || "Revisi ditolak oleh Admin Kampus",
                  })
                }
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2 text-xs font-semibold text-rose-700 hover:bg-rose-100 disabled:opacity-50"
              >
                <XCircle className="h-3.5 w-3.5" />
                Tolak & Kunci Semula
              </button>
              <button
                type="button"
                disabled={
                  parseScoreInput(resolveScore) === undefined ||
                  transitionMutation.isPending
                }
                onClick={() =>
                  transitionMutation.mutate({
                    gradeId: resolveModalGrade.id,
                    target_status: "LOCKED_ACADEMIC",
                    numeric_score: parseScoreInput(resolveScore),
                    revision_reason:
                      resolveNote.trim() || resolveModalGrade.revision_reason,
                  })
                }
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-emerald-600 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
              >
                {transitionMutation.isPending && (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                )}
                <Lock className="h-3.5 w-3.5" />
                Setujui Nilai Baru & Kunci
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default function GradesPage() {
  return (
    <AppShell
      title="Penilaian & Immutable Audit Log"
      subtitle="State machine nilai berjenjang dengan ABAC, sinkronisasi DAG KRS, dan jejak audit permanen PostgreSQL"
    >
      {(session) => <GradesContent session={session} />}
    </AppShell>
  );
}
