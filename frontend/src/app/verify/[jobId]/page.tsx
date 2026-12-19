import { VerifyPortal } from "@/components/verify-portal";

export default async function VerifyJobPage({
  params,
  searchParams,
}: {
  params: Promise<{ jobId: string }>;
  searchParams: Promise<{ sig?: string }>;
}) {
  const { jobId } = await params;
  const sp = await searchParams;
  return <VerifyPortal initialJobId={jobId} initialSig={sp.sig || ""} />;
}
