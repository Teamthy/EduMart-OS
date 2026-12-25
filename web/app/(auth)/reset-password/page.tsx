import type { Metadata } from "next";
import { NewPasswordForm } from "@/components/password-reset";

export const metadata: Metadata = { title: "Choose a new password", robots: { index: false } };

export default function ResetPasswordPage() {
  return (
    <>
      <h1 className="mb-4 font-display text-3xl leading-tight font-bold">Choose a new password</h1>
      <NewPasswordForm />
    </>
  );
}
