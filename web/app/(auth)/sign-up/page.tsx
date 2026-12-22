import type { Metadata } from "next";
import { AuthForm } from "@/components/auth-form";

export const metadata: Metadata = { title: "Create your account", robots: { index: false } };

export default function SignUpPage() {
  return (
    <>
      <h1 className="mb-4 font-display text-3xl leading-tight font-bold">Create your account</h1>
      <AuthForm mode="sign-up" />
    </>
  );
}
