"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  BookCheck,
  CalendarDays,
  Check,
  CheckCircle2,
  Clock,
  CreditCard,
  FlaskConical,
  GraduationCap,
  Layers,
  Loader2,
  Search,
  Send,
  Trash2,
  User,
} from "lucide-react";
import { AppShell } from "@/components/app-shell";
import {
  FeedbackAlert,
  RoleSwitchBanner,
  StatusPill,
  TableSkeleton,
} from "@/components/ui";
import {
  ApiError,
  fetchAcademicTerms,
  fetchClasses,
  fetchCompletedCourses,
  fetchMyEnrollments,
  submitKRS,
} from "@/lib/api";
import { formatDay, getCampusTheme, schedulesOverlap } from "@/lib/theme";
import type { AuthSession, ClassSection } from "@/lib/types";

type KRSTab = "catalog" | "timetable" | "enrolled";

const WEEKDAYS = [
  { day: 1, label: "Senin" },
  { day: 2, label: "Selasa" },
  { day: 3, label: "Rabu" },
  { day: 4, label: "Kamis" },
  { day: 5, label: "Jumat" },
];

function extractPrereqCode(label: string): string {
  return label.split(/\s+/)[0]?.trim().toUpperCase() || "";
}

function formatPrereqLabel(label: string): string {
  return label
    .replace(/\(min\s+(\d+)\.\)/gi, "(min $1.00)")
    .replace(/\(min\s+(\d+)\.(\d)\)/gi, "(min $1.$20)");
}

function KRSContent({ session }: { session: AuthSession }) {
  const queryClient = useQueryClient();
  const theme = getCampusTheme(session.tenant.code);
  const isStudent = session.user.role === "mahasiswa";

  const [activeTab, setActiveTab] = useState<KRSTab>("catalog");
  const [selected, setSelected] = useState<string[]>([]);
  const [searchQuery, setSearchQuery] = useState("");
  const [dayFilter, setDayFilter] = useState<number>(0);
  const [showLoadtestClass, setShowLoadtestClass] = useState(false);
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
    isUnpaidUKT?: boolean;
  } | null>(null);

  const termsQuery = useQuery({
    queryKey: ["terms", session.tenant.id],
    queryFn: () => fetchAcademicTerms(session),
  });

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

  const activeTerm = useMemo(
    () => termsQuery.data?.find((t) => t.is_active) || termsQuery.data?.[0],
    [termsQuery.data]
  );

  const enrolledClassIDs = useMemo(
    () => new Set(myQuery.data?.data.map((e) => e.class_section_id) || []),
    [myQuery.data]
  );

  const enrolledCourseCodes = useMemo(
    () => new Set(myQuery.data?.data.map((e) => e.course_code) || []),
    [myQuery.data]
  );

  const completedCodeMap = useMemo(() => {
    const map = new Map<string, number>();
    for (const cc of completedQuery.data || []) {
      map.set(cc.course_code.toUpperCase(), cc.grade_point);
    }
    return map;
  }, [completedQuery.data]);

  const classesById = useMemo(
    () => new Map((classesQuery.data || []).map((c) => [c.id, c])),
    [classesQuery.data]
  );

  const selectedClasses = useMemo(
    () =>
      selected
        .map((id) => classesById.get(id))
        .filter((c): c is ClassSection => Boolean(c)),
    [selected, classesById]
  );

  const selectedCredits = useMemo(
    () => selectedClasses.reduce((sum, c) => sum + c.credits, 0),
    [selectedClasses]
  );

  const totalCredits = myQuery.data?.meta.total_credits || 0;
  const maxCredits = myQuery.data?.meta.max_credits || 24;
  const lastIPS = myQuery.data?.meta.last_ips ?? session.user.last_ips ?? null;
  const projectedCredits = totalCredits + selectedCredits;
  const overCreditLimit = projectedCredits > maxCredits;

  const hasLoadtestClasses = useMemo(
    () =>
      (classesQuery.data || []).some(
        (c) => c.course_code === "IF999" || c.section_code.startsWith("RACE")
      ),
    [classesQuery.data]
  );

  const filteredClasses = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return (classesQuery.data || []).filter((cs) => {
      const isLoadtest =
        cs.course_code === "IF999" || cs.section_code.startsWith("RACE");
      if (isLoadtest && !showLoadtestClass) return false;
      if (dayFilter !== 0 && cs.day_of_week !== dayFilter) return false;
      if (!q) return true;
      return (
        cs.course_code.toLowerCase().includes(q) ||
        cs.course_name.toLowerCase().includes(q) ||
        cs.lecturer_name.toLowerCase().includes(q) ||
        cs.section_code.toLowerCase().includes(q)
      );
    });
  }, [classesQuery.data, searchQuery, dayFilter, showLoadtestClass]);

  function getConflictWith(cs: ClassSection): string | null {
    for (const ex of myQuery.data?.data || []) {
      if (ex.class_section_id === cs.id) continue;
      if (schedulesOverlap(cs, ex)) {
        return `${ex.course_code} (Terdaftar)`;
      }
    }
    for (const sel of selectedClasses) {
      if (sel.id === cs.id) continue;
      if (schedulesOverlap(cs, sel)) {
        return `${sel.course_code} (Dipilih)`;
      }
    }
    return null;
  }

  function getMissingPrereqs(cs: ClassSection): string[] {
    if (!isStudent || cs.prerequisites.length === 0) return [];
    return cs.prerequisites.filter((p) => {
      const code = extractPrereqCode(p);
      return !completedCodeMap.has(code);
    });
  }

  const submitMutation = useMutation({
    mutationFn: () => submitKRS(session, { class_section_ids: selected }),
    onSuccess: (created) => {
      setSelected([]);
      setFeedback({
        type: "success",
        text: `Berhasil mengajukan ${created.length} kelas KRS. Menunggu persetujuan Dosen Wali.`,
      });
      queryClient.invalidateQueries({ queryKey: ["my-enrollments"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
    },
    onError: (err) => {
      const isUnpaid = err instanceof ApiError && err.status === 402;
      setFeedback({
        type: "error",
        text:
          err instanceof ApiError
            ? `[HTTP ${err.status}] ${err.message}`
            : "Gagal mengajukan KRS.",
        isUnpaidUKT: isUnpaid,
      });
    },
  });

  function toggleClass(cs: ClassSection) {
    if (!isStudent) return;
    if (enrolledClassIDs.has(cs.id) || cs.remaining_quota <= 0) return;
    setFeedback(null);
    setSelected((prev) =>
      prev.includes(cs.id) ? prev.filter((x) => x !== cs.id) : [...prev, cs.id]
    );
  }

  // Timetable items combining enrolled + currently selected classes
  const timetableByDay = useMemo(() => {
    const map = new Map<
      number,
      Array<{
        id: string;
        courseCode: string;
        courseName: string;
        sectionCode: string;
        startTime: string;
        endTime: string;
        credits: number;
        kind: "APPROVED" | "PENDING_APPROVAL" | "DRAFT";
      }>
    >();
    for (const w of WEEKDAYS) map.set(w.day, []);

    for (const e of myQuery.data?.data || []) {
      const list = map.get(e.day_of_week);
      if (list) {
        list.push({
          id: e.id,
          courseCode: e.course_code,
          courseName: e.course_name,
          sectionCode: e.section_code,
          startTime: e.start_time,
          endTime: e.end_time,
          credits: e.credits,
          kind: e.status === "APPROVED" ? "APPROVED" : "PENDING_APPROVAL",
        });
      }
    }

    for (const sel of selectedClasses) {
      const list = map.get(sel.day_of_week);
      if (list) {
        list.push({
          id: sel.id,
          courseCode: sel.course_code,
          courseName: sel.course_name,
          sectionCode: sel.section_code,
          startTime: sel.start_time,
          endTime: sel.end_time,
          credits: sel.credits,
          kind: "DRAFT",
        });
      }
    }

    for (const list of map.values()) {
      list.sort((a, b) => a.startTime.localeCompare(b.startTime));
    }
    return map;
  }, [myQuery.data, selectedClasses]);

  const enrolledPct = Math.min(100, (totalCredits / maxCredits) * 100);
  const selectedPct = Math.min(
    100 - enrolledPct,
    (selectedCredits / maxCredits) * 100
  );

  return (
    <div className={selected.length > 0 ? "space-y-6 pb-24" : "space-y-6"}>
      {!isStudent && (
        <RoleSwitchBanner
          session={session}
          targetRole="mahasiswa"
          title="Mode Pratinjau — Pengisian KRS Khusus Mahasiswa"
          description={`Anda sedang masuk sebagai ${session.user.full_name}. Beralih ke akun Mahasiswa ${theme.shortLabel} dalam satu klik untuk memilih dan mengajukan kelas.`}
        />
      )}

      {/* Student Academic Overview Strip */}
      {isStudent && (
        <section className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <div className="rounded-3xl border border-slate-200/90 bg-white p-5 shadow-[0_1px_3px_rgba(15,23,42,0.04)] lg:col-span-5">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">
                Beban SKS Semester
              </p>
              {activeTerm && (
                <span className="rounded-full border border-slate-200 bg-slate-50 px-2.5 py-0.5 text-[11px] font-semibold text-slate-700">
                  {activeTerm.name}
                </span>
              )}
            </div>

            <div className="mt-3 flex items-baseline gap-2 tabular-nums">
              <span className="text-3xl font-extrabold tracking-tight text-slate-900">
                {totalCredits}
              </span>
              {selectedCredits > 0 && (
                <span
                  className={`text-base font-bold ${
                    overCreditLimit ? "text-rose-600" : theme.accentText
                  }`}
                >
                  +{selectedCredits}
                </span>
              )}
              <span className="text-sm font-semibold text-slate-400">
                / {maxCredits} SKS
              </span>
            </div>

            <p className="mt-1 text-xs text-slate-500">
              {session.user.nim ? (
                <>
                  NIM{" "}
                  <span className="font-mono font-semibold text-slate-700">
                    {session.user.nim}
                  </span>{" "}
                  ·{" "}
                </>
              ) : null}
              {lastIPS !== null
                ? `Batas SKS dihitung dari IPS ${lastIPS.toFixed(2)}`
                : "Batas SKS default mahasiswa baru"}
            </p>

            {/* Dual-segment progress bar */}
            <div className="mt-4 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-100">
              <div
                className={`h-full transition-all duration-300 ${theme.solidBg}`}
                style={{ width: `${enrolledPct}%` }}
              />
              {selectedCredits > 0 && (
                <div
                  className={`h-full transition-all duration-300 ${
                    overCreditLimit ? "bg-rose-500" : "bg-amber-400"
                  }`}
                  style={{ width: `${selectedPct}%` }}
                />
              )}
            </div>

            <div className="mt-2.5 flex items-center gap-4 text-[11px] text-slate-500">
              <span className="inline-flex items-center gap-1.5">
                <span className={`h-2 w-2 rounded-full ${theme.dot}`} />
                Terdaftar ({totalCredits} SKS)
              </span>
              {selectedCredits > 0 && (
                <span className="inline-flex items-center gap-1.5 font-medium text-slate-700">
                  <span
                    className={`h-2 w-2 rounded-full ${
                      overCreditLimit ? "bg-rose-500" : "bg-amber-400"
                    }`}
                  />
                  Dipilih (+{selectedCredits} SKS)
                </span>
              )}
            </div>
          </div>

          <div className="flex flex-col justify-between rounded-3xl border border-slate-200/90 bg-white p-5 shadow-[0_1px_3px_rgba(15,23,42,0.04)] lg:col-span-7">
            <div>
              <div className="flex items-center justify-between gap-2">
                <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
                  <BookCheck className="h-4 w-4 text-emerald-600" />
                  Mata Kuliah Lulus (Acuan Prasyarat DAG)
                </p>
                <span className="text-xs font-semibold text-slate-500 tabular-nums">
                  {completedQuery.data?.length ?? 0} MK Lulus
                </span>
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                {completedQuery.data?.length ? (
                  completedQuery.data.map((cc) => (
                    <span
                      key={cc.course_id}
                      className="inline-flex items-center gap-1.5 rounded-xl border border-emerald-200/90 bg-emerald-50/80 px-3 py-1.5 text-xs font-semibold text-emerald-900"
                    >
                      <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" />
                      <span className="font-mono font-bold">
                        {cc.course_code}
                      </span>
                      <span className="text-emerald-800">{cc.course_name}</span>
                      <span className="rounded-md bg-white px-1.5 py-0.5 font-mono text-[10px] font-bold text-emerald-700">
                        IP {cc.grade_point.toFixed(2)}
                      </span>
                    </span>
                  ))
                ) : (
                  <span className="text-xs text-slate-400">
                    Belum ada mata kuliah lulus tercatat.
                  </span>
                )}
              </div>
            </div>

            <p className="mt-4 border-t border-slate-100 pt-3 text-xs text-slate-500">
              Sistem otomatis menandai prasyarat terpenuhi dan mendeteksi
              bentrok jadwal secara langsung saat Anda memilih kelas.
            </p>
          </div>
        </section>
      )}

      {feedback && (
        <div className="space-y-2.5">
          <FeedbackAlert
            type={feedback.type}
            text={feedback.text}
            onClose={() => setFeedback(null)}
          />
          {feedback.isUnpaidUKT && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-indigo-200 bg-indigo-50/80 px-5 py-3.5 text-xs text-indigo-950">
              <span className="flex items-center gap-2 font-semibold">
                <CreditCard className="h-4 w-4 text-indigo-600" />
                Selesaikan tagihan UKT lewat Panel Simulator Payment Gateway
                untuk langsung membuka akses KRS.
              </span>
              <Link
                href="/billing"
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-xs font-bold text-white shadow-xs transition hover:bg-indigo-700"
              >
                Buka Tagihan UKT
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </div>
          )}
        </div>
      )}

      {/* Segmented View Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          role="tablist"
          aria-label="Tampilan KRS"
          className="inline-flex rounded-2xl border border-slate-200 bg-white p-1 shadow-2xs"
        >
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === "catalog"}
            onClick={() => setActiveTab("catalog")}
            className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold transition sm:text-sm ${
              activeTab === "catalog"
                ? `${theme.solidBg} text-white shadow-xs`
                : "text-slate-600 hover:text-slate-900"
            }`}
          >
            <Layers className="h-4 w-4" />
            Katalog Kelas
            <span
              className={`rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums ${
                activeTab === "catalog"
                  ? "bg-white/20 text-white"
                  : "bg-slate-100 text-slate-600"
              }`}
            >
              {filteredClasses.length}
            </span>
          </button>

          <button
            type="button"
            role="tab"
            aria-selected={activeTab === "timetable"}
            onClick={() => setActiveTab("timetable")}
            className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold transition sm:text-sm ${
              activeTab === "timetable"
                ? `${theme.solidBg} text-white shadow-xs`
                : "text-slate-600 hover:text-slate-900"
            }`}
          >
            <CalendarDays className="h-4 w-4" />
            Jadwal Mingguan
          </button>

          {isStudent && (
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "enrolled"}
              onClick={() => setActiveTab("enrolled")}
              className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold transition sm:text-sm ${
                activeTab === "enrolled"
                  ? `${theme.solidBg} text-white shadow-xs`
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              <GraduationCap className="h-4 w-4" />
              KRS Saya
              <span
                className={`rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums ${
                  activeTab === "enrolled"
                    ? "bg-white/20 text-white"
                    : "bg-slate-100 text-slate-600"
                }`}
              >
                {myQuery.data?.data.length ?? 0}
              </span>
            </button>
          )}
        </div>

        {hasLoadtestClasses && activeTab === "catalog" && (
          <label className="inline-flex cursor-pointer items-center gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-medium text-slate-600 shadow-2xs transition hover:bg-slate-50">
            <input
              type="checkbox"
              checked={showLoadtestClass}
              onChange={(e) => setShowLoadtestClass(e.target.checked)}
              className="h-3.5 w-3.5 rounded border-slate-300 text-indigo-600"
            />
            <FlaskConical className="h-3.5 w-3.5 text-slate-400" />
            Tampilkan kelas uji beban (IF999)
          </label>
        )}
      </div>

      {/* TAB 1: Catalog */}
      {activeTab === "catalog" && (
        <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
          {/* Search & Day Filters */}
          <div className="flex flex-col gap-3 border-b border-slate-100 px-6 py-4 md:flex-row md:items-center md:justify-between">
            <div className="relative flex-1 md:max-w-sm">
              <Search className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Cari kode MK, mata kuliah, atau dosen..."
                aria-label="Cari kelas terbuka"
                className="w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pr-3 pl-10 text-xs text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15"
              />
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() => setDayFilter(0)}
                className={`cursor-pointer rounded-lg px-2.5 py-1.5 text-xs font-semibold transition ${
                  dayFilter === 0
                    ? "bg-slate-900 text-white"
                    : "bg-slate-100 text-slate-600 hover:bg-slate-200/70"
                }`}
              >
                Semua Hari
              </button>
              {WEEKDAYS.map((w) => (
                <button
                  key={w.day}
                  type="button"
                  onClick={() => setDayFilter(w.day)}
                  className={`cursor-pointer rounded-lg px-2.5 py-1.5 text-xs font-semibold transition ${
                    dayFilter === w.day
                      ? "bg-slate-900 text-white"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200/70"
                  }`}
                >
                  {w.label}
                </button>
              ))}
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                <tr>
                  {isStudent && <th className="w-14 px-6 py-3.5">Pilih</th>}
                  <th className="px-5 py-3.5">Mata Kuliah</th>
                  <th className="px-5 py-3.5">Jadwal &amp; Pengajar</th>
                  <th className="px-5 py-3.5">Kelayakan &amp; Prasyarat</th>
                  <th className="px-6 py-3.5">Ketersediaan Kursi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {classesQuery.isLoading && (
                  <TableSkeleton rows={5} cols={isStudent ? 5 : 4} />
                )}

                {!classesQuery.isLoading && filteredClasses.length === 0 && (
                  <tr>
                    <td
                      colSpan={isStudent ? 5 : 4}
                      className="px-6 py-12 text-center"
                    >
                      <p className="text-sm font-semibold text-slate-700">
                        Tidak ada kelas yang sesuai filter
                      </p>
                      <p className="mt-1 text-xs text-slate-500">
                        Ubah pencarian atau pilih &ldquo;Semua Hari&rdquo; untuk
                        melihat seluruh kelas terbuka.
                      </p>
                    </td>
                  </tr>
                )}

                {filteredClasses.map((cs) => {
                  const already = enrolledClassIDs.has(cs.id);
                  const courseTaken =
                    !already && enrolledCourseCodes.has(cs.course_code);
                  const full = cs.remaining_quota <= 0;
                  const checked = selected.includes(cs.id);
                  const conflictLabel = isStudent ? getConflictWith(cs) : null;
                  const missingPrereqs = getMissingPrereqs(cs);
                  const selectable = isStudent && !already && !full;
                  const pct = Math.min(100, (cs.enrolled_count / cs.quota) * 100);

                  return (
                    <tr
                      key={cs.id}
                      onClick={() => selectable && toggleClass(cs)}
                      className={`transition ${
                        selectable ? "cursor-pointer" : ""
                      } ${
                        checked
                          ? `${theme.softBg}`
                          : already
                          ? "bg-slate-50/60"
                          : "bg-white hover:bg-slate-50/80"
                      }`}
                    >
                      {isStudent && (
                        <td
                          className="px-6 py-4"
                          onClick={(e) => e.stopPropagation()}
                        >
                          <button
                            type="button"
                            role="checkbox"
                            aria-checked={checked || already}
                            aria-label={`Pilih ${cs.course_code} ${cs.section_code}`}
                            disabled={!selectable}
                            onClick={() => toggleClass(cs)}
                            className={`flex h-5 w-5 cursor-pointer items-center justify-center rounded-md border transition disabled:cursor-not-allowed ${
                              already
                                ? "border-emerald-500 bg-emerald-500 text-white"
                                : checked
                                ? `border-transparent ${theme.solidBg} text-white`
                                : full
                                ? "border-slate-200 bg-slate-100"
                                : "border-slate-300 bg-white hover:border-slate-500"
                            }`}
                          >
                            {(checked || already) && (
                              <Check className="h-3.5 w-3.5 stroke-[3]" />
                            )}
                          </button>
                        </td>
                      )}

                      <td className="px-5 py-4">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="rounded-md bg-slate-900 px-2 py-0.5 font-mono text-[11px] font-bold text-white">
                            {cs.course_code}
                          </span>
                          <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-slate-700">
                            Kelas {cs.section_code}
                          </span>
                          <span className="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600 tabular-nums">
                            {cs.credits} SKS
                          </span>
                          {already && (
                            <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                              Sudah Diambil
                            </span>
                          )}
                          {courseTaken && (
                            <span className="rounded-full bg-slate-200 px-2 py-0.5 text-[10px] font-semibold text-slate-700">
                              MK Sama Terdaftar
                            </span>
                          )}
                        </div>
                        <p className="mt-1.5 font-bold text-slate-900">
                          {cs.course_name}
                        </p>
                      </td>

                      <td className="px-5 py-4 text-xs">
                        <p className="flex items-center gap-1.5 font-semibold text-slate-800 tabular-nums">
                          <Clock className="h-3.5 w-3.5 text-slate-400" />
                          {formatDay(cs.day_of_week)}, {cs.start_time}–
                          {cs.end_time}
                        </p>
                        <p className="mt-1 flex items-center gap-1.5 text-slate-500">
                          <User className="h-3.5 w-3.5 text-slate-400" />
                          {cs.lecturer_name}
                        </p>
                      </td>

                      <td className="px-5 py-4 text-xs">
                        <div className="flex flex-wrap gap-1.5">
                          {cs.prerequisites.length === 0 ? (
                            <span className="inline-flex items-center rounded-full border border-slate-200 bg-slate-50 px-2.5 py-0.5 text-[11px] font-medium text-slate-500">
                              Tanpa prasyarat
                            </span>
                          ) : missingPrereqs.length === 0 && isStudent ? (
                            <span className="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700">
                              <CheckCircle2 className="h-3 w-3" />
                              Prasyarat terpenuhi (
                              {cs.prerequisites.map(formatPrereqLabel).join(", ")}
                              )
                            </span>
                          ) : (
                            cs.prerequisites.map((p) => {
                              const met =
                                isStudent &&
                                completedCodeMap.has(extractPrereqCode(p));
                              const cleanLabel = formatPrereqLabel(p);
                              return (
                                <span
                                  key={p}
                                  className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${
                                    met
                                      ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                                      : "border-amber-200 bg-amber-50 text-amber-800"
                                  }`}
                                >
                                  {met ? (
                                    <CheckCircle2 className="h-3 w-3" />
                                  ) : (
                                    <AlertTriangle className="h-3 w-3" />
                                  )}
                                  {met ? cleanLabel : `Butuh ${cleanLabel}`}
                                </span>
                              );
                            })
                          )}

                          {conflictLabel && (
                            <span className="inline-flex items-center gap-1 rounded-full border border-rose-200 bg-rose-50 px-2.5 py-0.5 text-[11px] font-semibold text-rose-700">
                              <AlertTriangle className="h-3 w-3" />
                              Bentrok dengan {conflictLabel}
                            </span>
                          )}
                        </div>
                      </td>

                      <td className="px-6 py-4">
                        <div className="w-32">
                          <div className="flex items-center justify-between text-xs font-semibold tabular-nums">
                            <span
                              className={
                                full
                                  ? "text-rose-600"
                                  : cs.remaining_quota <= 5
                                  ? "text-amber-600"
                                  : "text-slate-800"
                              }
                            >
                              {full
                                ? "Kuota Penuh"
                                : `Sisa ${cs.remaining_quota}`}
                            </span>
                            <span className="text-slate-400">
                              {cs.enrolled_count}/{cs.quota}
                            </span>
                          </div>
                          <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-slate-100">
                            <div
                              className={`h-full rounded-full transition-all duration-300 ${
                                full
                                  ? "bg-rose-500"
                                  : pct >= 85
                                  ? "bg-amber-500"
                                  : theme.solidBg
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
      )}

      {/* TAB 2: Visual Weekly Timetable */}
      {activeTab === "timetable" && (
        <section className="rounded-3xl border border-slate-200/90 bg-white p-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-base font-bold text-slate-900">
                Pratinjau Jadwal Mingguan
              </h2>
              <p className="mt-0.5 text-xs text-slate-500">
                Menampilkan gabungan kelas yang sudah terdaftar dan kelas yang
                sedang Anda pilih di katalog.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-3 text-xs">
              <span className="inline-flex items-center gap-1.5 text-slate-600">
                <span className="h-2.5 w-2.5 rounded-full bg-emerald-500" />
                Disetujui
              </span>
              <span className="inline-flex items-center gap-1.5 text-slate-600">
                <span className="h-2.5 w-2.5 rounded-full bg-amber-400" />
                Menunggu Persetujuan
              </span>
              <span className="inline-flex items-center gap-1.5 text-slate-600">
                <span className="h-2.5 w-2.5 rounded-full bg-indigo-500" />
                Draft Pilihan
              </span>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-5">
            {WEEKDAYS.map((w) => {
              const items = timetableByDay.get(w.day) || [];
              return (
                <div
                  key={w.day}
                  className="flex flex-col rounded-2xl border border-slate-200/80 bg-slate-50/70 p-3.5"
                >
                  <div className="mb-3 flex items-center justify-between border-b border-slate-200/80 pb-2">
                    <span className="text-xs font-bold uppercase tracking-wider text-slate-700">
                      {w.label}
                    </span>
                    <span className="rounded-md bg-white px-1.5 py-0.5 text-[10px] font-bold text-slate-500 tabular-nums">
                      {items.length}
                    </span>
                  </div>

                  {items.length === 0 ? (
                    <p className="py-8 text-center text-xs text-slate-400">
                      Tidak ada kelas
                    </p>
                  ) : (
                    <div className="space-y-2.5">
                      {items.map((slot) => (
                        <div
                          key={`${slot.kind}-${slot.id}`}
                          className={`rounded-xl border p-3 shadow-2xs ${
                            slot.kind === "APPROVED"
                              ? "border-emerald-200 bg-emerald-50/80"
                              : slot.kind === "PENDING_APPROVAL"
                              ? "border-amber-200 bg-amber-50/80"
                              : "border-indigo-200 border-dashed bg-indigo-50/80"
                          }`}
                        >
                          <p className="font-mono text-[11px] font-bold text-slate-700 tabular-nums">
                            {slot.startTime}–{slot.endTime}
                          </p>
                          <p className="mt-1 text-xs font-bold text-slate-900">
                            {slot.courseCode} · {slot.sectionCode}
                          </p>
                          <p className="mt-0.5 text-[11px] leading-snug text-slate-600">
                            {slot.courseName}
                          </p>
                          <p className="mt-1.5 text-[10px] font-semibold text-slate-500">
                            {slot.credits} SKS ·{" "}
                            {slot.kind === "APPROVED"
                              ? "Disetujui"
                              : slot.kind === "PENDING_APPROVAL"
                              ? "Menunggu"
                              : "Draft Pilihan"}
                          </p>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* TAB 3: Enrolled KRS */}
      {activeTab === "enrolled" && isStudent && (
        <section className="overflow-hidden rounded-3xl border border-slate-200/90 bg-white shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
          <div className="flex items-center justify-between border-b border-slate-100 px-6 py-4">
            <div>
              <h2 className="text-base font-bold text-slate-900">
                Kartu Rencana Studi Terdaftar
              </h2>
              <p className="mt-0.5 text-xs text-slate-500">
                Total {totalCredits} SKS dari batas maksimal {maxCredits} SKS
                semester ini.
              </p>
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-100 text-left text-sm">
              <thead className="bg-slate-50/80 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                <tr>
                  <th className="px-6 py-3.5">Mata Kuliah</th>
                  <th className="px-5 py-3.5">Kelas</th>
                  <th className="px-5 py-3.5">Jadwal</th>
                  <th className="px-5 py-3.5">SKS</th>
                  <th className="px-6 py-3.5 text-right">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {myQuery.isLoading && <TableSkeleton rows={3} cols={5} />}
                {!myQuery.isLoading && myQuery.data?.data.length === 0 && (
                  <tr>
                    <td colSpan={5} className="px-6 py-12 text-center">
                      <p className="text-sm font-semibold text-slate-700">
                        Belum ada kelas yang diajukan
                      </p>
                      <p className="mt-1 text-xs text-slate-500">
                        Buka tab Katalog Kelas, centang mata kuliah yang Anda
                        inginkan, lalu klik Ajukan KRS.
                      </p>
                      <button
                        type="button"
                        onClick={() => setActiveTab("catalog")}
                        className={`mt-4 inline-flex cursor-pointer items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold text-white ${theme.solidBg} ${theme.solidHover}`}
                      >
                        Buka Katalog Kelas
                      </button>
                    </td>
                  </tr>
                )}
                {myQuery.data?.data.map((e) => (
                  <tr key={e.id} className="hover:bg-slate-50/70">
                    <td className="px-6 py-4">
                      <span className="mr-2 rounded-md bg-slate-900 px-2 py-0.5 font-mono text-[11px] font-bold text-white">
                        {e.course_code}
                      </span>
                      <span className="font-semibold text-slate-900">
                        {e.course_name}
                      </span>
                    </td>
                    <td className="px-5 py-4 text-xs font-semibold text-slate-600">
                      {e.section_code}
                    </td>
                    <td className="px-5 py-4 text-xs text-slate-600 tabular-nums">
                      {formatDay(e.day_of_week)}, {e.start_time}–{e.end_time}
                    </td>
                    <td className="px-5 py-4 text-xs font-bold text-slate-800 tabular-nums">
                      {e.credits}
                    </td>
                    <td className="px-6 py-4 text-right">
                      <StatusPill status={e.status} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Sticky Floating KRS Cart Bar */}
      {isStudent && selected.length > 0 && (
        <div className="fixed right-4 bottom-4 left-4 z-40 mx-auto max-w-4xl lg:left-76">
          <div className="flex flex-col gap-3 rounded-2xl border border-slate-800 bg-slate-900 px-5 py-4 text-white shadow-2xl shadow-slate-950/35 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-xs font-bold text-white">
                  {selected.length} kelas dipilih (+{selectedCredits} SKS)
                </span>
                <span className="text-xs text-slate-400">·</span>
                <span
                  className={`text-xs font-semibold tabular-nums ${
                    overCreditLimit ? "text-rose-400" : "text-emerald-400"
                  }`}
                >
                  Total {projectedCredits}/{maxCredits} SKS
                </span>
              </div>
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                {selectedClasses.map((sc) => (
                  <span
                    key={sc.id}
                    className="rounded-md bg-white/12 px-2 py-0.5 font-mono text-[11px] font-semibold text-white/90"
                  >
                    {sc.course_code} ({sc.section_code})
                  </span>
                ))}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <button
                type="button"
                onClick={() => setSelected([])}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-white/15 bg-white/5 px-3 py-2.5 text-xs font-semibold text-slate-200 transition hover:bg-white/10"
              >
                <Trash2 className="h-3.5 w-3.5" />
                Bersihkan
              </button>
              <button
                type="button"
                disabled={submitMutation.isPending}
                onClick={() => submitMutation.mutate()}
                className={`inline-flex cursor-pointer items-center gap-2 rounded-xl px-5 py-2.5 text-xs font-bold text-white shadow-sm transition disabled:cursor-not-allowed disabled:opacity-60 sm:text-sm ${theme.solidBg} ${theme.solidHover}`}
              >
                {submitMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Send className="h-4 w-4" />
                )}
                Ajukan KRS
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default function KRSPage() {
  return (
    <AppShell
      title="Pengisian KRS"
      subtitle="Pilih mata kuliah semester aktif, cek prasyarat & jadwal mingguan secara real-time"
    >
      {(session) => <KRSContent session={session} />}
    </AppShell>
  );
}
