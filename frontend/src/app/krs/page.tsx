"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  GraduationCap,
  Loader2,
  Send,
  Zap,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  ApiError,
  fetchClasses,
  fetchCompletedCourses,
  fetchMyEnrollments,
  submitKRS,
} from "@/lib/api";
import { formatDay, getCampusTheme } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

function KRSContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const isStudent = session.user.role === "mahasiswa";

  const [selected, setSelected] = useState<string[]>([]);
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const classesQuery = useQuery({
    queryKey: ["classes", session.tenant.id],
    queryFn: () => fetchClasses(session),
  });

  const myQuery = useQuery({
    queryKey: ["my-enrollments", session.user.id],
    queryFn: () => fetchMyEnrollments(session),
    enabled: isStudent,
  });

  const completedQuery = useQuery({
    queryKey: ["completed-courses", session.user.id],
    queryFn: () => fetchCompletedCourses(session),
    enabled: isStudent,
  });

  const enrolledClassIDs = useMemo(
    () => new Set(myQuery.data?.data.map((e) => e.class_section_id) || []),
    [myQuery.data]
  );

  const selectedCredits = useMemo(() => {
    const map = new Map((classesQuery.data || []).map((c) => [c.id, c.credits]));
    return selected.reduce((sum, id) => sum + (map.get(id) || 0), 0);
  }, [selected, classesQuery.data]);

  const submitMutation = useMutation({
    mutationFn: () => submitKRS(session, { class_section_ids: selected }),
    onSuccess: (created) => {
      setSelected([]);
      setFeedback({
        type: "success",
        text: `Berhasil mengajukan ${created.length} kelas KRS (status: PENDING_APPROVAL).`,
      });
      queryClient.invalidateQueries({ queryKey: ["my-enrollments"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal mengajukan KRS.",
      });
    },
  });

  function toggleClass(id: string) {
    setFeedback(null);
    setSelected((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  }

  const totalCredits = myQuery.data?.meta.total_credits || 0;
  const maxCredits = myQuery.data?.meta.max_credits || 24;

  return (
    <>
      {!isStudent && (
        <div className="flex items-start gap-3 rounded-2xl border border-amber-200 bg-amber-50 px-5 py-4 text-sm text-amber-900">
          <AlertCircle className="mt-0.5 h-5 w-5 shrink-0 text-amber-600" />
          <div>
            <p className="font-semibold">
              Anda masuk sebagai {session.user.full_name} ({session.user.role}).
            </p>
            <p className="mt-0.5 text-xs text-amber-800">
              Gunakan tombol <strong>Ganti Kampus / Peran</strong> di pojok kanan
              atas dan pilih akun <strong>Mahasiswa</strong> untuk mengajukan KRS.
            </p>
          </div>
        </div>
      )}

      {isStudent && (
        <section className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs">
            <p className="text-xs font-semibold text-slate-500">
              Beban SKS Terdaftar
            </p>
            <p className="mt-2 text-2xl font-bold text-slate-900">
              {totalCredits}{" "}
              <span className="text-sm font-medium text-slate-400">
                / {maxCredits} SKS
              </span>
            </p>
            <div className="mt-3 h-2 w-full overflow-hidden rounded-full bg-slate-100">
              <div
                className={`h-full rounded-full ${theme.solidBg}`}
                style={{
                  width: `${Math.min(100, (totalCredits / maxCredits) * 100)}%`,
                }}
              />
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs lg:col-span-2">
            <p className="text-xs font-semibold text-slate-500">
              Mata Kuliah Lulus (Acuan Prasyarat DAG)
            </p>
            <div className="mt-3 flex flex-wrap gap-2">
              {completedQuery.data?.length ? (
                completedQuery.data.map((cc) => (
                  <span
                    key={cc.course_id}
                    className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-800"
                  >
                    <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" />
                    {cc.course_code} — {cc.course_name} (IP{" "}
                    {cc.grade_point.toFixed(2)})
                  </span>
                ))
              ) : (
                <span className="text-xs text-slate-400">
                  Belum ada mata kuliah lulus tercatat.
                </span>
              )}
            </div>
          </div>
        </section>
      )}

      {feedback && (
        <div
          className={`flex items-start gap-2.5 rounded-2xl border px-4 py-3 text-sm ${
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

      {/* Open Classes */}
      <section className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-5 py-4 sm:px-6">
          <div>
            <h2 className="flex items-center gap-2 text-base font-bold text-slate-900">
              <Zap className={`h-4 w-4 ${theme.accentText}`} />
              Daftar Kelas Terbuka
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Dilindungi Redis Lua atomic gatekeeper + PostgreSQL{" "}
              <code className="rounded bg-slate-100 px-1 py-0.5">
                SELECT ... FOR UPDATE
              </code>{" "}
              (lock ordering menaik).
            </p>
          </div>
          {isStudent && (
            <button
              type="button"
              disabled={selected.length === 0 || submitMutation.isPending}
              onClick={() => submitMutation.mutate()}
              className={`inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold text-white shadow-xs transition disabled:cursor-not-allowed disabled:opacity-50 sm:text-sm ${theme.solidBg} ${theme.solidHover}`}
            >
              {submitMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Send className="h-4 w-4" />
              )}
              Ajukan KRS ({selected.length} kelas · {selectedCredits} SKS)
            </button>
          )}
        </div>

        <div className="overflow-x-auto">
          <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                {isStudent && <th className="w-12 px-5 py-3">Pilih</th>}
                <th className="px-5 py-3">Mata Kuliah</th>
                <th className="px-4 py-3">Jadwal &amp; Dosen</th>
                <th className="px-4 py-3">Prasyarat</th>
                <th className="px-5 py-3">Kuota</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {classesQuery.isLoading && (
                <tr>
                  <td
                    colSpan={isStudent ? 5 : 4}
                    className="px-6 py-8 text-center text-slate-500"
                  >
                    <Loader2 className="mr-2 inline h-4 w-4 animate-spin" />
                    Memuat kelas...
                  </td>
                </tr>
              )}
              {classesQuery.data?.map((cs) => {
                const already = enrolledClassIDs.has(cs.id);
                const full = cs.remaining_quota <= 0;
                const checked = selected.includes(cs.id);
                const pct = Math.min(100, (cs.enrolled_count / cs.quota) * 100);
                return (
                  <tr
                    key={cs.id}
                    className={
                      checked
                        ? theme.softBg
                        : already
                        ? "bg-slate-50/70"
                        : "bg-white"
                    }
                  >
                    {isStudent && (
                      <td className="px-5 py-3.5">
                        <input
                          type="checkbox"
                          checked={checked}
                          disabled={already || full}
                          onChange={() => toggleClass(cs.id)}
                          aria-label={`Pilih ${cs.course_code} ${cs.section_code}`}
                          className="h-4 w-4 rounded border-slate-300 text-slate-900 disabled:opacity-40"
                        />
                      </td>
                    )}
                    <td className="px-5 py-3.5">
                      <div className="flex items-center gap-2">
                        <code className="rounded bg-slate-100 px-1.5 py-0.5 text-xs font-bold text-slate-800">
                          {cs.course_code}
                        </code>
                        <span className="rounded border border-slate-200 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
                          {cs.section_code}
                        </span>
                        <span className="text-xs text-slate-500">
                          {cs.credits} SKS
                        </span>
                        {already && (
                          <span className="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-800">
                            Diambil
                          </span>
                        )}
                      </div>
                      <p className="mt-1 font-semibold text-slate-900">
                        {cs.course_name}
                      </p>
                    </td>
                    <td className="px-4 py-3.5 text-xs text-slate-600">
                      <p className="flex items-center gap-1 font-semibold text-slate-800">
                        <Clock className="h-3.5 w-3.5 text-slate-400" />
                        {formatDay(cs.day_of_week)}, {cs.start_time}–{cs.end_time}
                      </p>
                      <p className="mt-0.5 text-slate-500">{cs.lecturer_name}</p>
                    </td>
                    <td className="px-4 py-3.5 text-xs">
                      {cs.prerequisites.length ? (
                        <div className="flex flex-wrap gap-1">
                          {cs.prerequisites.map((p) => (
                            <span
                              key={p}
                              className="rounded-md border border-amber-200 bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-800"
                            >
                              {p}
                            </span>
                          ))}
                        </div>
                      ) : (
                        <span className="text-slate-400">Tidak ada</span>
                      )}
                    </td>
                    <td className="px-5 py-3.5">
                      <div className="w-28">
                        <div className="flex justify-between text-xs font-semibold">
                          <span className={full ? "text-rose-600" : "text-slate-800"}>
                            {full ? "Penuh" : `Sisa ${cs.remaining_quota}`}
                          </span>
                          <span className="text-slate-400">
                            {cs.enrolled_count}/{cs.quota}
                          </span>
                        </div>
                        <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-slate-100">
                          <div
                            className={`h-full rounded-full ${
                              full ? "bg-rose-500" : theme.solidBg
                            }`}
                            style={{ width: `${pct}%` }}
                          />
                        </div>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      {/* My Enrollments */}
      {isStudent && (
        <section className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-xs">
          <div className="border-b border-slate-100 px-5 py-4 sm:px-6">
            <h2 className="flex items-center gap-2 text-base font-bold text-slate-900">
              <GraduationCap className="h-4 w-4 text-slate-700" />
              KRS Saya Semester Ini
            </h2>
          </div>
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-5 py-3">Mata Kuliah</th>
                  <th className="px-4 py-3">Kelas</th>
                  <th className="px-4 py-3">Jadwal</th>
                  <th className="px-4 py-3">SKS</th>
                  <th className="px-5 py-3">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {myQuery.data?.data.length === 0 && (
                  <tr>
                    <td
                      colSpan={5}
                      className="px-6 py-8 text-center text-xs text-slate-400"
                    >
                      Belum ada kelas yang diajukan. Pilih kelas di atas lalu klik
                      Ajukan KRS.
                    </td>
                  </tr>
                )}
                {myQuery.data?.data.map((e) => (
                  <tr key={e.id}>
                    <td className="px-5 py-3 font-semibold text-slate-900">
                      <code className="mr-2 rounded bg-slate-100 px-1.5 py-0.5 text-xs">
                        {e.course_code}
                      </code>
                      {e.course_name}
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-600">
                      {e.section_code}
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-600">
                      {formatDay(e.day_of_week)}, {e.start_time}–{e.end_time}
                    </td>
                    <td className="px-4 py-3 text-xs font-semibold text-slate-700">
                      {e.credits}
                    </td>
                    <td className="px-5 py-3">
                      <span
                        className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${
                          e.status === "APPROVED"
                            ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                            : "border-amber-200 bg-amber-50 text-amber-800"
                        }`}
                      >
                        {e.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}

export default function KRSPage() {
  return (
    <AppShell
      title="Pengisian KRS (High-Concurrency)"
      subtitle="Validasi SKS, bentrok jadwal, prasyarat DAG, Redis Lua gatekeeper & FOR UPDATE"
    >
      {(session) => <KRSContent session={session} />}
    </AppShell>
  );
}
