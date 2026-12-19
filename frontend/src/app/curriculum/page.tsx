"use client";

import { useMemo, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  BookOpen,
  FlaskConical,
  GitBranch,
  Layers,
  Loader2,
  Plus,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import { FeedbackAlert, RoleSwitchBanner } from "@/components/ui";
import {
  ApiError,
  addPrerequisite,
  deletePrerequisite,
  fetchCourses,
  fetchCurriculums,
  fetchPrerequisites,
} from "@/lib/api";
import { getCampusTheme } from "@/lib/theme";
import type { AuthSession, Course, Prerequisite } from "@/lib/types";

interface LayeredCourse {
  course: Course;
  prereqCodes: string[];
  unlocksCodes: string[];
}

// Compute topological depth layers so courses render left-to-right from foundation to advanced.
function buildDAGLayers(
  courses: Course[],
  prereqs: Prerequisite[]
): LayeredCourse[][] {
  if (courses.length === 0) return [];

  const byId = new Map(courses.map((c) => [c.id, c]));
  const inDegree = new Map<string, number>();
  const outgoing = new Map<string, string[]>();
  const incomingCodes = new Map<string, string[]>();
  const outgoingCodes = new Map<string, string[]>();

  for (const c of courses) {
    inDegree.set(c.id, 0);
    outgoing.set(c.id, []);
    incomingCodes.set(c.id, []);
    outgoingCodes.set(c.id, []);
  }

  for (const pr of prereqs) {
    if (!byId.has(pr.course_id) || !byId.has(pr.prerequisite_course_id)) continue;
    inDegree.set(pr.course_id, (inDegree.get(pr.course_id) || 0) + 1);
    outgoing.get(pr.prerequisite_course_id)!.push(pr.course_id);
    incomingCodes.get(pr.course_id)!.push(pr.prerequisite_code);
    outgoingCodes.get(pr.prerequisite_course_id)!.push(pr.course_code);
  }

  const depth = new Map<string, number>();
  const queue: string[] = [];
  for (const c of courses) {
    if ((inDegree.get(c.id) || 0) === 0) {
      depth.set(c.id, 0);
      queue.push(c.id);
    }
  }

  while (queue.length > 0) {
    const curr = queue.shift()!;
    const currDepth = depth.get(curr) || 0;
    for (const next of outgoing.get(curr) || []) {
      depth.set(next, Math.max(depth.get(next) || 0, currDepth + 1));
      const deg = (inDegree.get(next) || 1) - 1;
      inDegree.set(next, deg);
      if (deg === 0) queue.push(next);
    }
  }

  const maxDepth = Math.max(0, ...Array.from(depth.values()));
  const layers: LayeredCourse[][] = Array.from(
    { length: maxDepth + 1 },
    () => []
  );

  for (const c of courses) {
    const lv = depth.get(c.id) ?? 0;
    layers[lv].push({
      course: c,
      prereqCodes: incomingCodes.get(c.id) || [],
      unlocksCodes: outgoingCodes.get(c.id) || [],
    });
  }

  for (const layer of layers) {
    layer.sort((a, b) => a.course.code.localeCompare(b.course.code));
  }

  return layers;
}

const LAYER_LABELS = [
  "Tahap 1 · Dasar",
  "Tahap 2 · Menengah",
  "Tahap 3 · Lanjutan",
  "Tahap 4 · Spesialisasi",
];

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
  const [deletingKey, setDeletingKey] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const visibleCourses = useMemo(
    () => (coursesQuery.data || []).filter((c) => c.code !== "IF999"),
    [coursesQuery.data]
  );

  const layers = useMemo(
    () => buildDAGLayers(visibleCourses, prereqsQuery.data || []),
    [visibleCourses, prereqsQuery.data]
  );

  // Find a ready-made cycle edge candidate (leaf -> root) to demonstrate Kahn's 422 rejection in 1 click.
  const cycleDemoPair = useMemo(() => {
    if (layers.length < 2) return null;
    const root = layers[0]?.[0]?.course;
    const deepest = layers[layers.length - 1]?.[0]?.course;
    if (!root || !deepest || root.id === deepest.id) return null;
    return {
      prereq: deepest,
      target: root,
    };
  }, [layers]);

  const addMutation = useMutation({
    mutationFn: (payload: {
      course_id: string;
      prerequisite_course_id: string;
      min_grade_point: number;
    }) => addPrerequisite(session, activeCurriculum!.id, payload),
    onSuccess: (created) => {
      setFeedback({
        type: "success",
        text: `Prasyarat berhasil ditambahkan: ${created.prerequisite_code} → ${created.course_code} (struktur DAG valid).`,
      });
      setCourseID("");
      setPrereqID("");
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

  const deleteMutation = useMutation({
    mutationFn: ({
      cID,
      pID,
    }: {
      cID: string;
      pID: string;
      label: string;
    }) => {
      setDeletingKey(`${pID}-${cID}`);
      return deletePrerequisite(session, activeCurriculum!.id, cID, pID);
    },
    onSuccess: (_res, vars) => {
      setDeletingKey(null);
      setFeedback({
        type: "success",
        text: `Relasi prasyarat ${vars.label} berhasil dihapus.`,
      });
      queryClient.invalidateQueries({ queryKey: ["prerequisites"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      setDeletingKey(null);
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal menghapus prasyarat.",
      });
    },
  });

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setFeedback(null);
    if (!courseID || !prereqID || !activeCurriculum) return;
    addMutation.mutate({
      course_id: courseID,
      prerequisite_course_id: prereqID,
      min_grade_point: parseFloat(minGP) || 2.0,
    });
  }

  function handleSimulateCycle() {
    if (!cycleDemoPair || !activeCurriculum) return;
    setFeedback(null);
    addMutation.mutate({
      course_id: cycleDemoPair.target.id,
      prerequisite_course_id: cycleDemoPair.prereq.id,
      min_grade_point: 2.0,
    });
  }

  const totalCredits = visibleCourses.reduce((sum, c) => sum + c.credits, 0);

  return (
    <>
      {!canEdit && (
        <RoleSwitchBanner
          session={session}
          targetRole="admin_prodi"
          title="Mode Baca — Pengaturan Kurikulum Khusus Admin Prodi / Kampus"
          description="Anda tetap dapat meninjau alur prasyarat mata kuliah di bawah ini. Beralih ke Admin Prodi untuk menambah, menghapus, atau menguji penolakan siklus DAG."
        />
      )}

      {feedback && (
        <FeedbackAlert
          type={feedback.type}
          text={feedback.text}
          onClose={() => setFeedback(null)}
        />
      )}

      {/* Visual Layered DAG Progression */}
      <section className="rounded-3xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
        <div className="flex flex-col gap-3 border-b border-slate-100 pb-5 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <BookOpen className={`h-5 w-5 ${theme.accentText}`} />
              <h2 className="text-lg font-bold text-slate-900">
                {activeCurriculum?.name || "Memuat kurikulum..."}
              </h2>
              <span
                className={`rounded-full border px-2.5 py-0.5 text-xs font-semibold tabular-nums ${theme.badge}`}
              >
                {visibleCourses.length} MK · {totalCredits} SKS
              </span>
            </div>
            <p className="mt-1 text-xs text-slate-500">
              Peta prasyarat disusun otomatis dari kiri ke kanan berdasarkan
              urutan topologis (Algoritma Kahn).
            </p>
          </div>

          {canEdit && cycleDemoPair && (
            <button
              type="button"
              disabled={addMutation.isPending}
              onClick={handleSimulateCycle}
              className="inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-xl border border-amber-300 bg-amber-50 px-3.5 py-2 text-xs font-semibold text-amber-900 transition hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-60"
            >
              <FlaskConical className="h-3.5 w-3.5 text-amber-700" />
              Uji Tolak Siklus ({cycleDemoPair.prereq.code} →{" "}
              {cycleDemoPair.target.code})
            </button>
          )}
        </div>

        {coursesQuery.isLoading ? (
          <div className="mt-6 grid grid-cols-1 gap-4 md:grid-cols-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <div
                key={i}
                className="h-52 animate-pulse rounded-2xl bg-slate-100"
              />
            ))}
          </div>
        ) : (
          <div
            className={`mt-6 grid grid-cols-1 gap-5 ${
              layers.length === 1
                ? "md:grid-cols-1"
                : layers.length === 2
                ? "md:grid-cols-2"
                : "lg:grid-cols-3"
            }`}
          >
            {layers.map((layer, idx) => (
              <div
                key={idx}
                className="flex flex-col rounded-2xl border border-slate-200/80 bg-slate-50/70 p-4"
              >
                <div className="mb-3.5 flex items-center justify-between border-b border-slate-200/70 pb-2.5">
                  <span className="flex items-center gap-1.5 text-xs font-bold text-slate-700">
                    <Layers className={`h-3.5 w-3.5 ${theme.accentText}`} />
                    {LAYER_LABELS[idx] || `Tahap ${idx + 1}`}
                  </span>
                  <span className="shrink-0 whitespace-nowrap rounded-md bg-white px-2 py-0.5 text-[10px] font-bold text-slate-500 tabular-nums shadow-2xs">
                    {layer.length} MK
                  </span>
                </div>

                <div className="space-y-3">
                  {layer.map(({ course, prereqCodes, unlocksCodes }) => (
                    <div
                      key={course.id}
                      className="rounded-xl border border-slate-200/90 bg-white p-4 shadow-2xs transition hover:border-slate-300 hover:shadow-xs"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-[11px] font-bold text-white">
                          {course.code}
                        </span>
                        <span className="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600 tabular-nums">
                          {course.credits} SKS
                        </span>
                      </div>

                      <p className="mt-2 text-sm font-bold text-slate-900">
                        {course.name}
                      </p>

                      <div className="mt-3 flex flex-wrap gap-1.5 border-t border-slate-100 pt-2.5 text-[11px]">
                        {prereqCodes.length > 0 ? (
                          <span className="rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 font-medium text-amber-800">
                            Butuh: {prereqCodes.join(", ")}
                          </span>
                        ) : (
                          <span className="rounded-md bg-emerald-50 px-2 py-0.5 font-medium text-emerald-700">
                            Tanpa prasyarat
                          </span>
                        )}

                        {unlocksCodes.length > 0 && (
                          <span className="rounded-md bg-indigo-50 px-2 py-0.5 font-medium text-indigo-700">
                            Membuka: {unlocksCodes.join(", ")}
                          </span>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Prerequisite Edges & Editor */}
      <section className="rounded-3xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <GitBranch className={`h-5 w-5 ${theme.accentText}`} />
            <h2 className="text-base font-bold text-slate-900">
              Relasi Prasyarat Aktif
            </h2>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-700">
            <ShieldCheck className="h-3.5 w-3.5" />
            Bebas Siklus (DAG Terverifikasi)
          </span>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          {prereqsQuery.data?.length === 0 && (
            <p className="col-span-full py-4 text-xs text-slate-400">
              Belum ada relasi prasyarat pada kurikulum ini.
            </p>
          )}
          {prereqsQuery.data?.map((pr) => {
            const key = `${pr.prerequisite_course_id}-${pr.course_id}`;
            const isDeleting = deletingKey === key && deleteMutation.isPending;
            return (
              <div
                key={key}
                className="flex items-center justify-between gap-2 rounded-2xl border border-slate-200/90 bg-slate-50/70 px-3.5 py-3"
              >
                <div className="flex min-w-0 items-center gap-2 text-xs">
                  <span className="rounded-md bg-white px-2 py-1 font-mono font-bold text-slate-900 shadow-2xs">
                    {pr.prerequisite_code}
                  </span>
                  <ArrowRight className="h-3.5 w-3.5 shrink-0 text-slate-400" />
                  <span className="rounded-md bg-white px-2 py-1 font-mono font-bold text-slate-900 shadow-2xs">
                    {pr.course_code}
                  </span>
                  <span className="truncate text-[11px] font-medium text-slate-500 tabular-nums">
                    min {pr.min_grade_point.toFixed(2)}
                  </span>
                </div>

                {canEdit && (
                  <button
                    type="button"
                    disabled={isDeleting}
                    aria-label={`Hapus prasyarat ${pr.prerequisite_code} ke ${pr.course_code}`}
                    onClick={() =>
                      deleteMutation.mutate({
                        cID: pr.course_id,
                        pID: pr.prerequisite_course_id,
                        label: `${pr.prerequisite_code} → ${pr.course_code}`,
                      })
                    }
                    className="cursor-pointer rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600 disabled:opacity-50"
                  >
                    {isDeleting ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Trash2 className="h-3.5 w-3.5" />
                    )}
                  </button>
                )}
              </div>
            );
          })}
        </div>

        {canEdit && activeCurriculum && (
          <form
            onSubmit={handleSubmit}
            className="mt-6 grid grid-cols-1 gap-4 border-t border-slate-100 pt-6 sm:grid-cols-12"
          >
            <div className="sm:col-span-4">
              <label
                htmlFor="prereqSelect"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Mata Kuliah Prasyarat (Wajib Lulus)
              </label>
              <select
                id="prereqSelect"
                required
                value={prereqID}
                onChange={(e) => setPrereqID(e.target.value)}
                className="w-full cursor-pointer rounded-xl border border-slate-300 bg-white px-3 py-2.5 text-xs font-medium text-slate-900 outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/15"
              >
                <option value="">Pilih mata kuliah...</option>
                {visibleCourses.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.code} — {c.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="sm:col-span-4">
              <label
                htmlFor="targetCourseSelect"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Mata Kuliah Tujuan
              </label>
              <select
                id="targetCourseSelect"
                required
                value={courseID}
                onChange={(e) => setCourseID(e.target.value)}
                className="w-full cursor-pointer rounded-xl border border-slate-300 bg-white px-3 py-2.5 text-xs font-medium text-slate-900 outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/15"
              >
                <option value="">Pilih mata kuliah...</option>
                {visibleCourses.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.code} — {c.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="sm:col-span-2">
              <label
                htmlFor="minGPInput"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Nilai Min (IP)
              </label>
              <input
                id="minGPInput"
                type="number"
                step="0.25"
                min="0"
                max="4"
                value={minGP}
                onChange={(e) => setMinGP(e.target.value)}
                className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2.5 text-xs font-semibold text-slate-900 tabular-nums outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/15"
              />
            </div>

            <div className="flex items-end sm:col-span-2">
              <button
                type="submit"
                disabled={addMutation.isPending}
                className={`inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-xl px-4 py-2.5 text-xs font-bold text-white shadow-xs transition disabled:cursor-not-allowed disabled:opacity-50 ${theme.solidBg} ${theme.solidHover}`}
              >
                {addMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Plus className="h-4 w-4" />
                )}
                Tambah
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
      title="Kurikulum & Prasyarat"
      subtitle="Struktur mata kuliah berjenjang dengan validasi graf asiklik (DAG)"
    >
      {(session) => <CurriculumContent session={session} />}
    </AppShell>
  );
}
