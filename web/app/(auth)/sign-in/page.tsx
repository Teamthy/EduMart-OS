import type { Metadata } from "next";
import { AuthForm } from "@/components/auth-form";

export const metadata: Metadata = { title: "Sign in", robots: { index: false } };

export default function SignInPage() {
  return (
    <>
      <h1 className="mb-4 text-2xl font-extrabold">Sign in</h1>
      <AuthForm mode="sign-in" />
    </>
  );
}
