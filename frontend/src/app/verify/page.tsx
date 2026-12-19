import { VerifyPortal } from "@/components/verify-portal";

export default async function VerifyIndexPage({
  searchParams,
}: {
  searchParams: Promise<{ job_id?: string; sig?: string }>;
}) {
  const sp = await searchParams;
  return (
    <VerifyPortal
      initialJobId={sp.job_id || ""}
      initialSig={sp.sig || ""}
    />
  );
}
