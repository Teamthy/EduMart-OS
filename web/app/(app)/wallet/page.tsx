import type { Metadata } from "next";
import { WalletScreen } from "@/components/wallet/wallet-screen";

export const metadata: Metadata = { title: "Your points" };

export default function WalletPage() {
  return <WalletScreen />;
}
