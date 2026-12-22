import type { Metadata } from "next";
import { AuthForm } from "@/components/auth-form";

export const metadata: Metadata = { title: "Sign in", robots: { index: false } };

export default function SignInPage() {
  return (
    <>
      <h1 className="mb-4 font-display text-3xl leading-tight font-bold">Sign in</h1>
      <AuthForm mode="sign-in" />
    </>
  );
}
