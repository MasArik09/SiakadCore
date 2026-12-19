"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  ArrowRight,
  BookOpen,
  CheckCircle2,
  GitBranch,
  Plus,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  ApiError,
  addPrerequisite,
  fetchCourses,
  fetchCurriculums,
  fetchPrerequisites,
} from "@/lib/api";
import { getCampusTheme } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

function CurriculumContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const canEdit =
    session.user.role === "admin_kampus" ||
    session.user.role === "admin_prodi" ||
    session.user.role === "super_admin";

  const curriculumsQuery = useQuery({
    queryKey: ["curriculums", session.tenant.id],
    queryFn: () => fetchCurriculums(session),
  });

  const activeCurriculum = curriculumsQuery.data?.[0];

  const coursesQuery = useQuery({
    queryKey: ["courses", activeCurriculum?.id],
    queryFn: () => fetchCourses(session, activeCurriculum!.id),
    enabled: Boolean(activeCurriculum),
  });

  const prereqsQuery = useQuery({
    queryKey: ["prerequisites", activeCurriculum?.id],
    queryFn: () => fetchPrerequisites(session, activeCurriculum!.id),
    enabled: Boolean(activeCurriculum),
  });

  const [courseID, setCourseID] = useState("");
  const [prereqID, setPrereqID] = useState("");
  const [minGP, setMinGP] = useState("2.00");
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const addMutation = useMutation({
    mutationFn: () =>
      addPrerequisite(session, activeCurriculum!.id, {
        course_id: courseID,
        prerequisite_course_id: prereqID,
        min_grade_point: parseFloat(minGP) || 2.0,
      }),
    onSuccess: (created) => {
      setFeedback({
        type: "success",
        text: `Prasyarat ditambahkan: ${created.prerequisite_code} → ${created.course_code} (DAG valid).`,
      });
      queryClient.invalidateQueries({ queryKey: ["prerequisites"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal menambahkan prasyarat.",
      });
    },
  });

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setFeedback(null);
    if (!courseID || !prereqID) return;
    addMutation.mutate();
  }

  return (
    <>
      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <BookOpen className={`h-5 w-5 ${theme.accentText}`} />
            <h2 className="text-base font-bold text-slate-900">
              {activeCurriculum?.name || "Memuat kurikulum..."}
            </h2>
          </div>
          <span className={`rounded-full border px-2.5 py-0.5 text-xs font-semibold ${theme.badge}`}>
            {coursesQuery.data?.length ?? 0} Mata Kuliah
          </span>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          {coursesQuery.data?.map((c) => (
            <div
              key={c.id}
              className="rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-3"
            >
              <div className="flex items-center justify-between">
                <code className="rounded bg-white px-1.5 py-0.5 text-xs font-bold text-slate-800 shadow-2xs">
                  {c.code}
                </code>
                <span className="text-xs font-semibold text-slate-500">
                  {c.credits} SKS
                </span>
              </div>
              <p className="mt-1.5 text-sm font-semibold text-slate-900">
                {c.name}
              </p>
            </div>
          ))}
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs sm:p-6">
        <div className="flex items-center gap-2">
          <GitBranch className={`h-5 w-5 ${theme.accentText}`} />
          <h2 className="text-base font-bold text-slate-900">
            Graf Prasyarat (DAG — Algoritma Kahn)
          </h2>
        </div>
        <p className="mt-1 text-xs text-slate-500">
          Setiap penambahan relasi divalidasi dengan <em>Topological Sort</em>.
          Ketergantungan melingkar (misal <code>IF101 → IF201 → IF301 → IF101</code>)
          otomatis ditolak dengan <code>422 Unprocessable Entity</code>.
        </p>

        <div className="mt-4 flex flex-wrap gap-2">
          {prereqsQuery.data?.map((pr) => (
            <div
              key={`${pr.prerequisite_course_id}-${pr.course_id}`}
              className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-slate-800"
            >
              <code className="rounded bg-white px-1.5 py-0.5 font-bold">
                {pr.prerequisite_code}
              </code>
              <ArrowRight className="h-3.5 w-3.5 text-slate-400" />
              <code className="rounded bg-white px-1.5 py-0.5 font-bold">
                {pr.course_code}
              </code>
              <span className="text-[11px] font-normal text-slate-500">
                (min {pr.min_grade_point.toFixed(2)})
              </span>
            </div>
          ))}
        </div>

        {feedback && (
          <div
            className={`mt-4 flex items-start gap-2 rounded-xl border px-3.5 py-2.5 text-xs font-medium ${
              feedback.type === "success"
                ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                : "border-rose-200 bg-rose-50 text-rose-800"
            }`}
          >
            {feedback.type === "success" ? (
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />
            ) : (
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            )}
            <span>{feedback.text}</span>
          </div>
        )}

        {canEdit && activeCurriculum && (
          <form
            onSubmit={handleSubmit}
            className="mt-5 grid grid-cols-1 gap-3 border-t border-slate-100 pt-5 sm:grid-cols-4"
          >
            <div>
              <label className="mb-1 block text-[11px] font-semibold uppercase text-slate-500">
                Prasyarat (Harus Lulus)
              </label>
              <select
                required
                value={prereqID}
                onChange={(e) => setPrereqID(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs text-slate-900"
              >
                <option value="">Pilih MK...</option>
                {coursesQuery.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.code} — {c.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-semibold uppercase text-slate-500">
                Mata Kuliah Tujuan
              </label>
              <select
                required
                value={courseID}
                onChange={(e) => setCourseID(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs text-slate-900"
              >
                <option value="">Pilih MK...</option>
                {coursesQuery.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.code} — {c.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-semibold uppercase text-slate-500">
                Min IP
              </label>
              <input
                type="number"
                step="0.25"
                min="0"
                max="4"
                value={minGP}
                onChange={(e) => setMinGP(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs text-slate-900"
              />
            </div>
            <div className="flex items-end">
              <button
                type="submit"
                disabled={addMutation.isPending}
                className={`inline-flex w-full items-center justify-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold text-white ${theme.solidBg} ${theme.solidHover} disabled:opacity-50`}
              >
                <Plus className="h-4 w-4" />
                Tambah Prasyarat
              </button>
            </div>
          </form>
        )}
      </section>
    </>
  );
}

export default function CurriculumPage() {
  return (
    <AppShell
      title="Kurikulum & Validator Prasyarat DAG"
      subtitle="Penolakan circular dependency menggunakan Topological Sort (Algoritma Kahn)"
    >
      {(session) => <CurriculumContent session={session} />}
    </AppShell>
  );
}
