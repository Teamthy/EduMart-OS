import type { Metadata } from "next";
import { WalletAdmin } from "@/components/admin/wallet";

export const metadata: Metadata = { title: "Wallet" };

export default async function WalletAdminPage({ params }: { params: Promise<{ profileId: string }> }) {
  const { profileId } = await params;
  // Another person's wallet is another form: nothing typed for one may show on another.
  return <WalletAdmin key={profileId} profileId={profileId} />;
}
