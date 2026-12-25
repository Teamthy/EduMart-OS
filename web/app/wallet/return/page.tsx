import type { Metadata } from "next";
import { Suspense } from "react";
import { PaymentReturn } from "@/components/wallet/payment-return";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { title: "Your top-up", robots: { index: false } };

// Where Paystack sends the student back to. It sits outside the signed-in area so that someone
// whose sign-in has run out is told so, and keeps the address, instead of being sent away.
export default function PaymentReturnPage() {
  return (
    <SessionProvider>
      <Suspense fallback={null}>
        <PaymentReturn />
      </Suspense>
    </SessionProvider>
  );
}
