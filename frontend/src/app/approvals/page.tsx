"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  Check,
  CheckCircle2,
  ClipboardCheck,
  Loader2,
  X,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  ApiError,
  approveEnrollment,
  fetchAdviseeEnrollments,
} from "@/lib/api";
import { formatDay } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

function ApprovalsContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const canApprove =
    session.user.role === "dosen" ||
    session.user.role === "admin_prodi" ||
    session.user.role === "admin_kampus";

  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
  } | null>(null);

  const adviseesQuery = useQuery({
    queryKey: ["advisee-enrollments", session.user.id],
    queryFn: () => fetchAdviseeEnrollments(session),
    enabled: canApprove,
  });

  const actionMutation = useMutation({
    mutationFn: ({ id, status }: { id: string; status: "APPROVED" | "DROPPED" }) =>
      approveEnrollment(session, id, status),
    onSuccess: (updated) => {
      setFeedback({
        type: "success",
        text: `KRS ${updated.course_code} (${updated.student_name}) diubah menjadi ${updated.status}.`,
      });
      queryClient.invalidateQueries({ queryKey: ["advisee-enrollments"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal memperbarui status KRS.",
      });
    },
  });

  return (
    <>
      {!canApprove && (
        <div className="flex items-start gap-3 rounded-2xl border border-amber-200 bg-amber-50 px-5 py-4 text-sm text-amber-900">
          <AlertCircle className="mt-0.5 h-5 w-5 shrink-0 text-amber-600" />
          <div>
            <p className="font-semibold">
              Halaman ini khusus Dosen Wali / Admin.
            </p>
            <p className="mt-0.5 text-xs text-amber-800">
              Beralih ke akun <strong>Dosen Wali</strong> via tombol{" "}
              <strong>Ganti Kampus / Peran</strong> untuk menyetujui atau menolak
              KRS mahasiswa bimbingan (ABAC{" "}
              <code>advisor_id == dosen.id</code>).
            </p>
          </div>
        </div>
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

      {canApprove && (
        <section className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 px-5 py-4 sm:px-6">
            <div>
              <h2 className="flex items-center gap-2 text-base font-bold text-slate-900">
                <ClipboardCheck className="h-4 w-4 text-slate-700" />
                Pengajuan KRS Mahasiswa Bimbingan
              </h2>
              <p className="mt-0.5 text-xs text-slate-500">
                Hanya menampilkan mahasiswa dengan{" "}
                <code className="rounded bg-slate-100 px-1 py-0.5">
                  advisor_id == {session.user.id.slice(0, 8)}…
                </code>
                .
              </p>
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-5 py-3">Mahasiswa</th>
                  <th className="px-4 py-3">Mata Kuliah</th>
                  <th className="px-4 py-3">Jadwal</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-5 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {adviseesQuery.isLoading && (
                  <tr>
                    <td colSpan={5} className="px-6 py-8 text-center text-slate-500">
                      <Loader2 className="mr-2 inline h-4 w-4 animate-spin" />
                      Memuat pengajuan KRS...
                    </td>
                  </tr>
                )}
                {adviseesQuery.data?.length === 0 && (
                  <tr>
                    <td
                      colSpan={5}
                      className="px-6 py-8 text-center text-xs text-slate-400"
                    >
                      Belum ada pengajuan KRS dari mahasiswa bimbingan Anda.
                    </td>
                  </tr>
                )}
                {adviseesQuery.data?.map((e) => (
                  <tr key={e.id}>
                    <td className="px-5 py-3.5">
                      <p className="font-semibold text-slate-900">
                        {e.student_name}
                      </p>
                      <p className="text-xs text-slate-500">{e.student_email}</p>
                    </td>
                    <td className="px-4 py-3.5">
                      <code className="mr-1.5 rounded bg-slate-100 px-1.5 py-0.5 text-xs font-bold">
                        {e.course_code}
                      </code>
                      <span className="font-medium text-slate-800">
                        {e.course_name}
                      </span>
                      <span className="ml-1.5 text-xs text-slate-500">
                        ({e.credits} SKS · {e.section_code})
                      </span>
                    </td>
                    <td className="px-4 py-3.5 text-xs text-slate-600">
                      {formatDay(e.day_of_week)}, {e.start_time}–{e.end_time}
                    </td>
                    <td className="px-4 py-3.5">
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
                    <td className="px-5 py-3.5 text-right">
                      <div className="inline-flex gap-1.5">
                        {e.status !== "APPROVED" && (
                          <button
                            type="button"
                            disabled={actionMutation.isPending}
                            onClick={() =>
                              actionMutation.mutate({
                                id: e.id,
                                status: "APPROVED",
                              })
                            }
                            className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-50"
                          >
                            <Check className="h-3.5 w-3.5" />
                            Setujui
                          </button>
                        )}
                        <button
                          type="button"
                          disabled={actionMutation.isPending}
                          onClick={() =>
                            actionMutation.mutate({
                              id: e.id,
                              status: "DROPPED",
                            })
                          }
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-100 disabled:opacity-50"
                        >
                          <X className="h-3.5 w-3.5" />
                          Drop
                        </button>
                      </div>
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

export default function ApprovalsPage() {
  return (
    <AppShell
      title="Persetujuan KRS Dosen Wali"
      subtitle="Validasi ABAC (advisor_id == dosen.id) & pengembalian kuota otomatis saat drop"
    >
      {(session) => <ApprovalsContent session={session} />}
    </AppShell>
  );
}
