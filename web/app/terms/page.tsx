import type { Metadata } from "next";
import { LegalPage } from "@/components/legal-page";

export const metadata: Metadata = { title: "Terms of use", description: "The terms for using Edumart." };

export default function TermsPage() {
  return (
    <LegalPage title="Terms of use">
      <p>By creating an account you agree to these terms.</p>
      <h2>What Edumart is</h2>
      <p>
        Edumart is a practice tool. It is not connected to JAMB or WAEC. Scores in Edumart are estimates to guide your study and
        do not predict or guarantee a result in any examination.
      </p>
      <h2>Your account</h2>
      <ul>
        <li>Your account is for you alone. Do not share your password.</li>
        <li>If you are under 18, a parent or guardian must agree to you using Edumart.</li>
        <li>Do not copy, sell or publish questions and explanations from Edumart.</li>
      </ul>
      <h2>Questions and answers</h2>
      <p>
        We work to keep every question and explanation correct. If you think one is wrong, report it and we will check it. Sample
        questions are original practice material and are not past examination questions.
      </p>
      <h2>Changes</h2>
      <p>We may update these terms. We will tell you in the app before a change takes effect.</p>
    </LegalPage>
  );
}
