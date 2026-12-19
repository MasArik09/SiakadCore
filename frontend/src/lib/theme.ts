import type { UserRole } from "./types";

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
}

export function getCampusTheme(code?: string): CampusTheme {
  if (code === "kampus-a") {
    return {
      badge: "bg-indigo-100 text-indigo-800 border-indigo-200",
      softBg: "bg-indigo-50/80",
      border: "border-indigo-200",
      accentText: "text-indigo-700",
      solidBg: "bg-indigo-600",
      solidHover: "hover:bg-indigo-700",
      dot: "bg-indigo-500",
      ring: "focus:ring-indigo-500",
      shortLabel: "Kampus A",
    };
  }
  if (code === "kampus-b") {
    return {
      badge: "bg-emerald-100 text-emerald-800 border-emerald-200",
      softBg: "bg-emerald-50/80",
      border: "border-emerald-200",
      accentText: "text-emerald-700",
      solidBg: "bg-emerald-600",
      solidHover: "hover:bg-emerald-700",
      dot: "bg-emerald-500",
      ring: "focus:ring-emerald-500",
      shortLabel: "Kampus B",
    };
  }
  return {
    badge: "bg-slate-100 text-slate-800 border-slate-200",
    softBg: "bg-slate-50",
    border: "border-slate-200",
    accentText: "text-slate-700",
    solidBg: "bg-slate-800",
    solidHover: "hover:bg-slate-900",
    dot: "bg-slate-500",
    ring: "focus:ring-slate-500",
    shortLabel: code || "Tenant",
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

export function roleBadgeClass(role: UserRole): string {
  switch (role) {
    case "admin_kampus":
      return "bg-violet-100 text-violet-800 border-violet-200";
    case "admin_prodi":
      return "bg-sky-100 text-sky-800 border-sky-200";
    case "dosen":
      return "bg-amber-100 text-amber-800 border-amber-200";
    case "mahasiswa":
      return "bg-slate-100 text-slate-700 border-slate-200";
    default:
      return "bg-rose-100 text-rose-800 border-rose-200";
  }
}

const dayNames = ["", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"];

export function formatDay(dayOfWeek: number): string {
  return dayNames[dayOfWeek] || `Hari ${dayOfWeek}`;
}
