"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BookOpen,
  Check,
  CheckCheck,
  CheckCircle2,
  Clock,
  Loader2,
  Search,
  ShieldCheck,
  X,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  Avatar,
  FeedbackAlert,
  RoleSwitchBanner,
  StatCard,
  StatusPill,
  TableSkeleton,
} from "@/components/ui";
import {
  ApiError,
  approveEnrollment,
  fetchAdviseeEnrollments,
} from "@/lib/api";
import { formatDay } from "@/lib/theme";
import type { AuthSession } from "@/lib/types";

type ApprovalFilter = "all" | "PENDING_APPROVAL" | "APPROVED";

function ApprovalsContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const canApprove =
    session.user.role === "dosen" ||
    session.user.role === "admin_prodi" ||
    session.user.role === "admin_kampus";

  const [filter, setFilter] = useState<ApprovalFilter>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const [busyID, setBusyID] = useState<string | null>(null);
  const [batchApproving, setBatchApproving] = useState(false);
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
    mutationFn: ({
      id,
      status,
    }: {
      id: string;
      status: "APPROVED" | "DROPPED";
    }) => {
      setBusyID(id);
      return approveEnrollment(session, id, status);
    },
    onSuccess: (updated) => {
      setBusyID(null);
      setFeedback({
        type: "success",
        text:
          updated.status === "APPROVED"
            ? `KRS ${updated.course_code} milik ${updated.student_name} telah disetujui.`
            : `KRS ${updated.course_code} milik ${updated.student_name} dibatalkan dan kuota kelas telah dikembalikan.`,
      });
      queryClient.invalidateQueries({ queryKey: ["advisee-enrollments"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      setBusyID(null);
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal memperbarui status KRS.",
      });
    },
  });

  const allItems = adviseesQuery.data || [];
  const pendingItems = useMemo(
    () => allItems.filter((e) => e.status === "PENDING_APPROVAL"),
    [allItems]
  );
  const approvedItems = useMemo(
    () => allItems.filter((e) => e.status === "APPROVED"),
    [allItems]
  );
  const totalCredits = useMemo(
    () => allItems.reduce((sum, e) => sum + e.credits, 0),
    [allItems]
  );

  const filteredItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return allItems.filter((e) => {
      if (filter !== "all" && e.status !== filter) return false;
      if (!q) return true;
      return (
        (e.student_name || "").toLowerCase().includes(q) ||
        (e.student_email || "").toLowerCase().includes(q) ||
        e.course_code.toLowerCase().includes(q) ||
        e.course_name.toLowerCase().includes(q)
      );
    });
  }, [allItems, filter, searchQuery]);

  async function handleApproveAllPending() {
    if (pendingItems.length === 0) return;
    setBatchApproving(true);
    setFeedback(null);
    let successCount = 0;
    try {
      for (const item of pendingItems) {
        await approveEnrollment(session, item.id, "APPROVED");
        successCount++;
      }
      setFeedback({
        type: "success",
        text: `Berhasil menyetujui ${successCount} pengajuan KRS sekaligus.`,
      });
    } catch (err) {
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message} (${successCount} berhasil sebelumnya).`
            : "Sebagian persetujuan gagal diproses.",
      });
    } finally {
      setBatchApproving(false);
      queryClient.invalidateQueries({ queryKey: ["advisee-enrollments"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    }
  }

  return (
    <>
      {!canApprove && (
        <RoleSwitchBanner
          session={session}
          targetRole="dosen"
          title="Halaman Khusus Dosen Wali"
          description="Persetujuan KRS dilindungi otorisasi ABAC (hanya Dosen Wali yang ditugaskan kepada mahasiswa terkait yang berhak menyetujui atau membatalkan KRS)."
        />
      )}

      {canApprove && (
        <>
          <section className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <StatCard
              label="Menunggu Persetujuan"
              value={adviseesQuery.isLoading ? "—" : pendingItems.length}
              hint="Perlu ditinjau Dosen Wali"
              tone={pendingItems.length > 0 ? "amber" : "default"}
              icon={<Clock className="h-4 w-4 text-amber-600" />}
            />
            <StatCard
              label="Sudah Disetujui"
              value={adviseesQuery.isLoading ? "—" : approvedItems.length}
              hint="Terdaftar resmi pada semester aktif"
              tone="emerald"
              icon={<CheckCircle2 className="h-4 w-4 text-emerald-600" />}
            />
            <StatCard
              label="Total SKS Bimbingan"
              value={adviseesQuery.isLoading ? "—" : `${totalCredits} SKS`}
              hint="Terproteksi ABAC advisor_id"
              icon={<BookOpen className="h-4 w-4 text-indigo-600" />}
            />
          </section>

          {feedback && (
            <FeedbackAlert
              type={feedback.type}
              text={feedback.text}
              onClose={() => setFeedback(null)}
            />
          )}

          <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
            <div className="flex flex-col gap-4 border-b border-slate-100 px-6 py-5 lg:flex-row lg:items-center lg:justify-between">
              <div>
                <div className="flex items-center gap-2">
                  <h2 className="text-base font-bold text-slate-900">
                    Daftar Pengajuan KRS Bimbingan
                  </h2>
                  <span className="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-700">
                    <ShieldCheck className="h-3 w-3" />
                    ABAC Aktif
                  </span>
                </div>
                <p className="mt-0.5 text-xs text-slate-500">
                  Pembatalan (Drop) otomatis mengembalikan kursi kelas ke
                  PostgreSQL &amp; Redis secara sinkron.
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2.5">
                <div className="relative flex-1 sm:w-56 sm:flex-none">
                  <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
                  <input
                    type="search"
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    placeholder="Cari mahasiswa atau MK..."
                    aria-label="Cari pengajuan KRS"
                    className="w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pr-3 pl-9 text-xs text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15"
                  />
                </div>

                <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50/80 p-0.5">
                  {[
                    { key: "all" as const, label: "Semua" },
                    { key: "PENDING_APPROVAL" as const, label: "Menunggu" },
                    { key: "APPROVED" as const, label: "Disetujui" },
                  ].map((tab) => (
                    <button
                      key={tab.key}
                      type="button"
                      onClick={() => setFilter(tab.key)}
                      className={`cursor-pointer rounded-lg px-2.5 py-1.5 text-xs font-semibold transition ${
                        filter === tab.key
                          ? "bg-white text-slate-900 shadow-2xs"
                          : "text-slate-500 hover:text-slate-800"
                      }`}
                    >
                      {tab.label}
                    </button>
                  ))}
                </div>

                {pendingItems.length > 0 && (
                  <button
                    type="button"
                    disabled={batchApproving || actionMutation.isPending}
                    onClick={handleApproveAllPending}
                    className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    {batchApproving ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <CheckCheck className="h-3.5 w-3.5" />
                    )}
                    Setujui Semua ({pendingItems.length})
                  </button>
                )}
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
                <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  <tr>
                    <th className="px-6 py-3.5">Mahasiswa</th>
                    <th className="px-5 py-3.5">Mata Kuliah</th>
                    <th className="px-5 py-3.5">Jadwal</th>
                    <th className="px-5 py-3.5">Status</th>
                    <th className="px-6 py-3.5 text-right">Tindakan</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {adviseesQuery.isLoading && (
                    <TableSkeleton rows={3} cols={5} />
                  )}

                  {!adviseesQuery.isLoading && filteredItems.length === 0 && (
                    <tr>
                      <td colSpan={5} className="px-6 py-12 text-center">
                        <p className="text-sm font-semibold text-slate-700">
                          {allItems.length === 0
                            ? "Belum ada pengajuan KRS masuk"
                            : "Tidak ada pengajuan yang cocok dengan filter"}
                        </p>
                        <p className="mt-1 text-xs text-slate-500">
                          {allItems.length === 0
                            ? "Beralih ke akun Mahasiswa untuk mengajukan kelas KRS, lalu kembali ke sini sebagai Dosen Wali."
                            : "Ubah kata kunci pencarian atau pilih tab Semua."}
                        </p>
                      </td>
                    </tr>
                  )}

                  {filteredItems.map((e) => {
                    const rowBusy = busyID === e.id && actionMutation.isPending;
                    return (
                      <tr key={e.id} className="transition hover:bg-slate-50/70">
                        <td className="px-6 py-4">
                          <div className="flex items-center gap-3">
                            <Avatar
                              name={e.student_name || "Mahasiswa"}
                              role="mahasiswa"
                              size="sm"
                            />
                            <div className="min-w-0">
                              <p className="truncate font-semibold text-slate-900">
                                {e.student_name}
                              </p>
                              <p className="truncate text-xs text-slate-500">
                                {e.student_email}
                              </p>
                            </div>
                          </div>
                        </td>

                        <td className="px-5 py-4">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-[11px] font-bold text-white">
                              {e.course_code}
                            </span>
                            <span className="rounded-md border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[11px] font-semibold text-slate-700">
                              {e.section_code}
                            </span>
                            <span className="text-xs font-semibold text-slate-500 tabular-nums">
                              {e.credits} SKS
                            </span>
                          </div>
                          <p className="mt-1 font-semibold text-slate-900">
                            {e.course_name}
                          </p>
                        </td>

                        <td className="px-5 py-4 text-xs text-slate-600 tabular-nums">
                          {formatDay(e.day_of_week)}, {e.start_time}–
                          {e.end_time}
                        </td>

                        <td className="px-5 py-4">
                          <StatusPill status={e.status} />
                        </td>

                        <td className="px-6 py-4 text-right">
                          <div className="inline-flex items-center gap-2">
                            {e.status !== "APPROVED" && (
                              <button
                                type="button"
                                disabled={rowBusy || batchApproving}
                                onClick={() =>
                                  actionMutation.mutate({
                                    id: e.id,
                                    status: "APPROVED",
                                  })
                                }
                                className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl bg-emerald-600 px-3 py-2 text-xs font-semibold text-white shadow-2xs transition hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
                              >
                                {rowBusy ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                ) : (
                                  <Check className="h-3.5 w-3.5" />
                                )}
                                Setujui
                              </button>
                            )}

                            <button
                              type="button"
                              disabled={rowBusy || batchApproving}
                              onClick={() =>
                                actionMutation.mutate({
                                  id: e.id,
                                  status: "DROPPED",
                                })
                              }
                              className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700 transition hover:bg-rose-100 disabled:cursor-not-allowed disabled:opacity-50"
                            >
                              <X className="h-3.5 w-3.5" />
                              Batalkan
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </>
  );
}

export default function ApprovalsPage() {
  return (
    <AppShell
      title="Persetujuan KRS"
      subtitle="Tinjau, setujui, atau batalkan pengajuan KRS mahasiswa bimbingan akademik"
    >
      {(session) => <ApprovalsContent session={session} />}
    </AppShell>
  );
}
