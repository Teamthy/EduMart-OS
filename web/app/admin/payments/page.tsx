import type { Metadata } from "next";
import { Suspense } from "react";
import { PaymentList } from "@/components/admin/payment-list";

export const metadata: Metadata = { title: "Payments" };

export default function PaymentsPage() {
  return (
    <Suspense fallback={null}>
      <PaymentList />
    </Suspense>
  );
}
