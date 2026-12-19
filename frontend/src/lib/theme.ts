import type {
  EnrollmentStatus,
  GradeStatus,
  InvoiceStatus,
  TranscriptJobStatus,
  UserRole,
} from "./types";

export interface CampusTheme {
  badge: string;
  softBg: string;
  border: string;
  accentText: string;
  solidBg: string;
  solidHover: string;
  dot: string;
  ring: string;
  shortLabel: string;
  sidebarBg: string;
  sidebarBorder: string;
  sidebarMuted: string;
  sidebarActive: string;
  sidebarHover: string;
  heroGradient: string;
  avatarBg: string;
}

export function getCampusTheme(code?: string): CampusTheme {
  if (code === "kampus-a") {
    return {
      badge: "bg-indigo-50 text-indigo-700 border-indigo-200/80",
      softBg: "bg-indigo-50/70",
      border: "border-indigo-200/80",
      accentText: "text-indigo-700",
      solidBg: "bg-indigo-600",
      solidHover: "hover:bg-indigo-700",
      dot: "bg-indigo-500",
      ring: "focus-visible:ring-indigo-500",
      shortLabel: "Kampus A",
      sidebarBg: "bg-[#0d1b36]",
      sidebarBorder: "border-white/10",
      sidebarMuted: "text-indigo-200/70",
      sidebarActive: "bg-indigo-500/20 text-white ring-1 ring-inset ring-indigo-400/35",
      sidebarHover: "hover:bg-white/[0.06] hover:text-white",
      heroGradient: "from-[#0d1b36] via-[#152a52] to-[#1d3b72]",
      avatarBg: "bg-indigo-600 text-white",
    };
  }
  if (code === "kampus-b") {
    return {
      badge: "bg-emerald-50 text-emerald-700 border-emerald-200/80",
      softBg: "bg-emerald-50/70",
      border: "border-emerald-200/80",
      accentText: "text-emerald-700",
      solidBg: "bg-emerald-600",
      solidHover: "hover:bg-emerald-700",
      dot: "bg-emerald-500",
      ring: "focus-visible:ring-emerald-500",
      shortLabel: "Kampus B",
      sidebarBg: "bg-[#062621]",
      sidebarBorder: "border-white/10",
      sidebarMuted: "text-emerald-200/70",
      sidebarActive: "bg-emerald-500/20 text-white ring-1 ring-inset ring-emerald-400/35",
      sidebarHover: "hover:bg-white/[0.06] hover:text-white",
      heroGradient: "from-[#062621] via-[#0b3b33] to-[#0f5146]",
      avatarBg: "bg-emerald-600 text-white",
    };
  }
  return {
    badge: "bg-slate-100 text-slate-700 border-slate-200",
    softBg: "bg-slate-50",
    border: "border-slate-200",
    accentText: "text-slate-700",
    solidBg: "bg-slate-900",
    solidHover: "hover:bg-slate-800",
    dot: "bg-slate-500",
    ring: "focus-visible:ring-slate-500",
    shortLabel: code || "Tenant",
    sidebarBg: "bg-slate-950",
    sidebarBorder: "border-white/10",
    sidebarMuted: "text-slate-400",
    sidebarActive: "bg-white/15 text-white ring-1 ring-inset ring-white/20",
    sidebarHover: "hover:bg-white/[0.06] hover:text-white",
    heroGradient: "from-slate-900 via-slate-800 to-slate-900",
    avatarBg: "bg-slate-800 text-white",
  };
}

export function formatRole(role: UserRole): string {
  switch (role) {
    case "super_admin":
      return "Super Admin";
    case "admin_kampus":
      return "Admin Kampus";
    case "admin_prodi":
      return "Admin Prodi";
    case "dosen":
      return "Dosen Wali";
    case "mahasiswa":
      return "Mahasiswa";
    default:
      return role;
  }
}

export function roleDescription(role: UserRole): string {
  switch (role) {
    case "admin_kampus":
      return "Pantau seluruh direktori kampus, semester & kunci Ed25519";
    case "admin_prodi":
      return "Kelola kurikulum, mata kuliah & prasyarat DAG prodi";
    case "dosen":
      return "Tinjau, setujui, atau batalkan pengajuan KRS bimbingan";
    case "mahasiswa":
      return "Pilih kelas, cek bentrok jadwal & ajukan KRS semester";
    default:
      return "Akses administratif penuh lintas modul";
  }
}

export function roleBadgeClass(role: UserRole): string {
  switch (role) {
    case "admin_kampus":
      return "bg-violet-50 text-violet-700 border-violet-200/80";
    case "admin_prodi":
      return "bg-sky-50 text-sky-700 border-sky-200/80";
    case "dosen":
      return "bg-amber-50 text-amber-800 border-amber-200/80";
    case "mahasiswa":
      return "bg-slate-100 text-slate-700 border-slate-200/80";
    default:
      return "bg-rose-50 text-rose-700 border-rose-200/80";
  }
}

export function roleAvatarClass(role: UserRole): string {
  switch (role) {
    case "admin_kampus":
      return "bg-violet-100 text-violet-800 ring-violet-200/70";
    case "admin_prodi":
      return "bg-sky-100 text-sky-800 ring-sky-200/70";
    case "dosen":
      return "bg-amber-100 text-amber-800 ring-amber-200/70";
    case "mahasiswa":
      return "bg-indigo-100 text-indigo-800 ring-indigo-200/70";
    default:
      return "bg-slate-200 text-slate-800 ring-slate-300/70";
  }
}

export function getInitials(name?: string): string {
  if (!name) return "SC";
  const cleaned = name
    .replace(/^(Prof\.|Dr\.|Ir\.|H\.|Hj\.)\s*/gi, "")
    .trim();
  const parts = cleaned.split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "SC";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

export function formatEnrollmentStatus(status: EnrollmentStatus): {
  label: string;
  badgeClass: string;
  dotClass: string;
} {
  switch (status) {
    case "APPROVED":
      return {
        label: "Disetujui",
        badgeClass: "bg-emerald-50 text-emerald-700 border-emerald-200/80",
        dotClass: "bg-emerald-500",
      };
    case "DROPPED":
      return {
        label: "Dibatalkan",
        badgeClass: "bg-rose-50 text-rose-700 border-rose-200/80",
        dotClass: "bg-rose-500",
      };
    default:
      return {
        label: "Menunggu Persetujuan",
        badgeClass: "bg-amber-50 text-amber-800 border-amber-200/80",
        dotClass: "bg-amber-500",
      };
  }
}

const dayNames = ["", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"];

export function formatDay(dayOfWeek: number): string {
  return dayNames[dayOfWeek] || `Hari ${dayOfWeek}`;
}

export function schedulesOverlap(
  a: { day_of_week: number; start_time: string; end_time: string },
  b: { day_of_week: number; start_time: string; end_time: string }
): boolean {
  if (a.day_of_week !== b.day_of_week) return false;
  return a.start_time < b.end_time && b.start_time < a.end_time;
}

export function formatRupiah(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount);
}

export function formatInvoiceStatus(status: InvoiceStatus): {
  label: string;
  badgeClass: string;
  dotClass: string;
} {
  switch (status) {
    case "PAID":
      return {
        label: "Lunas",
        badgeClass: "bg-emerald-50 text-emerald-700 border-emerald-200/80",
        dotClass: "bg-emerald-500",
      };
    case "EXPIRED":
      return {
        label: "Kedaluwarsa",
        badgeClass: "bg-rose-50 text-rose-700 border-rose-200/80",
        dotClass: "bg-rose-500",
      };
    case "LATE_PAYMENT_REVIEW":
      return {
        label: "Tinjauan Bayar Terlambat",
        badgeClass: "bg-violet-50 text-violet-700 border-violet-200/80",
        dotClass: "bg-violet-500",
      };
    case "CANCELLED":
      return {
        label: "Dibatalkan",
        badgeClass: "bg-slate-100 text-slate-600 border-slate-200",
        dotClass: "bg-slate-400",
      };
    default:
      return {
        label: "Belum Lunas",
        badgeClass: "bg-amber-50 text-amber-800 border-amber-200/80",
        dotClass: "bg-amber-500",
      };
  }
}

export function formatGradeStatus(status: GradeStatus): {
  label: string;
  badgeClass: string;
  dotClass: string;
} {
  switch (status) {
    case "LOCKED_ACADEMIC":
      return {
        label: "Terkunci (Akademik)",
        badgeClass: "bg-emerald-50 text-emerald-700 border-emerald-200/80",
        dotClass: "bg-emerald-500",
      };
    case "APPROVED_PRODI":
      return {
        label: "Disetujui Prodi",
        badgeClass: "bg-sky-50 text-sky-700 border-sky-200/80",
        dotClass: "bg-sky-500",
      };
    case "SUBMITTED":
      return {
        label: "Diajukan Dosen",
        badgeClass: "bg-indigo-50 text-indigo-700 border-indigo-200/80",
        dotClass: "bg-indigo-500",
      };
    case "GRADE_REVISION_REQUEST":
      return {
        label: "Permintaan Revisi",
        badgeClass: "bg-rose-50 text-rose-700 border-rose-200/80",
        dotClass: "bg-rose-500",
      };
    default:
      return {
        label: "Draft",
        badgeClass: "bg-amber-50 text-amber-800 border-amber-200/80",
        dotClass: "bg-amber-500",
      };
  }
}

export function formatTranscriptStatus(status: TranscriptJobStatus): {
  label: string;
  badgeClass: string;
  dotClass: string;
} {
  switch (status) {
    case "COMPLETED":
      return {
        label: "Siap Unduh & Terverifikasi",
        badgeClass: "bg-emerald-50 text-emerald-700 border-emerald-200/80",
        dotClass: "bg-emerald-500",
      };
    case "FAILED":
      return {
        label: "Gagal",
        badgeClass: "bg-rose-50 text-rose-700 border-rose-200/80",
        dotClass: "bg-rose-500",
      };
    default:
      return {
        label: "Diproses Worker...",
        badgeClass: "bg-amber-50 text-amber-800 border-amber-200/80",
        dotClass: "bg-amber-500",
      };
  }
}

export function previewLetterGrade(score: number): {
  letter: string;
  gp: number;
} {
  if (score >= 85) return { letter: "A", gp: 4.0 };
  if (score >= 80) return { letter: "A-", gp: 3.75 };
  if (score >= 75) return { letter: "B+", gp: 3.5 };
  if (score >= 70) return { letter: "B", gp: 3.0 };
  if (score >= 65) return { letter: "B-", gp: 2.75 };
  if (score >= 60) return { letter: "C+", gp: 2.5 };
  if (score >= 55) return { letter: "C", gp: 2.0 };
  if (score >= 45) return { letter: "D", gp: 1.0 };
  return { letter: "E", gp: 0.0 };
}
