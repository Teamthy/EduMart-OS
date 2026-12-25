import type { Metadata } from "next";
import { ForgotPasswordForm } from "@/components/password-reset";

export const metadata: Metadata = { title: "Forgot your password?", robots: { index: false } };

export default function ForgotPasswordPage() {
  return (
    <>
      <h1 className="mb-2 font-display text-3xl leading-tight font-bold">Forgot your password?</h1>
      <ForgotPasswordForm />
    </>
  );
}
