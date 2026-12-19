"use client";

import type { ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  AlertCircle,
  ArrowRightLeft,
  CheckCircle2,
  Loader2,
  X,
} from "lucide-react";
import { useAuth } from "@/components/auth-provider";
import { demoSwitch } from "@/lib/api";
import {
  formatEnrollmentStatus,
  formatRole,
  getInitials,
  roleAvatarClass,
} from "@/lib/theme";
import type { AuthSession, EnrollmentStatus, UserRole } from "@/lib/types";

export function Avatar({
  name,
  role,
  size = "md",
}: {
  name: string;
  role: UserRole;
  size?: "sm" | "md" | "lg";
}) {
  const dims =
    size === "sm"
      ? "h-7 w-7 text-[11px]"
      : size === "lg"
      ? "h-11 w-11 text-sm"
      : "h-9 w-9 text-xs";
  return (
    <span
      aria-hidden="true"
      className={`inline-flex shrink-0 items-center justify-center rounded-full font-bold ring-1 ${dims} ${roleAvatarClass(
        role
      )}`}
    >
      {getInitials(name)}
    </span>
  );
}

export function StatusPill({ status }: { status: EnrollmentStatus }) {
  const cfg = formatEnrollmentStatus(status);
  return (
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-semibold ${cfg.badgeClass}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${cfg.dotClass}`} />
      {cfg.label}
    </span>
  );
}

export function StatCard({
  label,
  value,
  hint,
  icon,
  tone = "default",
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  icon: ReactNode;
  tone?: "default" | "accent" | "emerald" | "amber";
}) {
  const styles =
    tone === "emerald"
      ? "border-emerald-200/80 bg-gradient-to-br from-emerald-50/90 to-white"
      : tone === "amber"
      ? "border-amber-200/80 bg-gradient-to-br from-amber-50/80 to-white"
      : tone === "accent"
      ? "border-indigo-200/80 bg-gradient-to-br from-indigo-50/70 to-white"
      : "border-slate-200/80 bg-white";

  return (
    <div
      className={`rounded-2xl border p-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)] transition duration-200 hover:shadow-md hover:shadow-slate-900/[0.04] ${styles}`}
    >
      <div className="flex items-start justify-between gap-3">
        <p className="text-xs font-semibold tracking-wide text-slate-500">
          {label}
        </p>
        <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-slate-100/90 text-slate-700">
          {icon}
        </div>
      </div>
      <div className="mt-3 text-2xl font-bold tracking-tight text-slate-900 tabular-nums">
        {value}
      </div>
      {hint && <div className="mt-1.5 text-xs text-slate-500">{hint}</div>}
    </div>
  );
}

export function FeedbackAlert({
  type,
  text,
  onClose,
}: {
  type: "success" | "error";
  text: string;
  onClose?: () => void;
}) {
  const isSuccess = type === "success";
  return (
    <div
      role="status"
      aria-live="polite"
      className={`flex items-start justify-between gap-3 rounded-2xl border px-4 py-3.5 text-sm shadow-xs ${
        isSuccess
          ? "border-emerald-200 bg-emerald-50 text-emerald-900"
          : "border-rose-200 bg-rose-50 text-rose-900"
      }`}
    >
      <div className="flex items-start gap-2.5">
        {isSuccess ? (
          <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
        ) : (
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
        )}
        <span className="leading-relaxed font-medium">{text}</span>
      </div>
      {onClose && (
        <button
          type="button"
          onClick={onClose}
          aria-label="Tutup notifikasi"
          className="cursor-pointer rounded-lg p-1 text-current/60 transition hover:bg-black/5 hover:text-current"
        >
          <X className="h-4 w-4" />
        </button>
      )}
    </div>
  );
}

export function RoleSwitchBanner({
  session,
  targetRole,
  title,
  description,
}: {
  session: AuthSession;
  targetRole: UserRole;
  title: string;
  description: string;
}) {
  const { setSession } = useAuth();
  const switchMutation = useMutation({
    mutationFn: () =>
      demoSwitch({
        tenant_code: session.tenant.code,
        role: targetRole,
      }),
    onSuccess: (next) => setSession(next),
  });

  return (
    <div className="flex flex-col gap-4 rounded-2xl border border-amber-200/90 bg-gradient-to-r from-amber-50 via-amber-50/60 to-white p-5 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex items-start gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-amber-100 text-amber-700">
          <AlertCircle className="h-5 w-5" />
        </div>
        <div>
          <p className="text-sm font-bold text-slate-900">{title}</p>
          <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
            {description}
          </p>
        </div>
      </div>

      <button
        type="button"
        disabled={switchMutation.isPending}
        onClick={() => switchMutation.mutate()}
        className="inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-xs font-semibold text-white shadow-xs transition hover:bg-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-900 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
      >
        {switchMutation.isPending ? (
          <Loader2 className="h-4 w-4 animate-spin" />
        ) : (
          <ArrowRightLeft className="h-4 w-4" />
        )}
        Beralih ke {formatRole(targetRole)}
      </button>
    </div>
  );
}

export function TableSkeleton({ rows = 4, cols = 4 }: { rows?: number; cols?: number }) {
  return (
    <>
      {Array.from({ length: rows }).map((_, r) => (
        <tr key={r} className="animate-pulse">
          {Array.from({ length: cols }).map((__, c) => (
            <td key={c} className="px-5 py-4">
              <div className="h-4 w-full max-w-[180px] rounded-md bg-slate-200/75" />
              {c === 0 && (
                <div className="mt-2 h-3 w-28 rounded-md bg-slate-100" />
              )}
            </td>
          ))}
        </tr>
      ))}
    </>
  );
}
