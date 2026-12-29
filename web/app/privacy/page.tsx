import type { Metadata } from "next";
import { LegalPage } from "@/components/legal-page";

export const metadata: Metadata = {
  title: "Privacy policy",
  description: "What Edumart collects about students, why, and the choices you have.",
};

export default function PrivacyPage() {
  return (
    <LegalPage title="Privacy policy">
      <p>
        Edumart is an exam practice service for students in Nigeria. We handle personal information in line with the Nigeria Data
        Protection Act 2023. This page says what we collect, why, and what you can do about it.
      </p>

      <h2>What we collect</h2>
      <ul>
        <li>Your email address and password, used to sign you in. Passwords are stored only in a scrambled form we cannot read.</li>
        <li>Your first name, the exam and year you are preparing for, and the subjects you choose.</li>
        <li>Whether you told us you are under 18. We do not ask for your date of birth.</li>
        <li>Your practice and exam activity: the questions you answered, your scores and the time you took.</li>
        <li>Your display settings, such as text size.</li>
      </ul>
      <p>We do not collect your address, your school, your contacts, your location or your photograph.</p>

      <h2>Why we collect it</h2>
      <ul>
        <li>To let you sign in and keep your progress when you change phones.</li>
        <li>To score your work and show you which topics need more practice.</li>
        <li>To keep the service secure and working.</li>
      </ul>
      <p>We do not sell personal information and we do not show advertising based on it.</p>

      <h2>If you are under 18</h2>
      <p>
        If you are under 18, a parent or guardian must agree to you using Edumart. We ask you to confirm this when you set up your
        account. A parent or guardian can ask us to show, correct or delete a child&apos;s information at any time.
      </p>

      <h2>Where it is kept</h2>
      <p>
        Your information is stored with our hosting providers on servers outside Nigeria. It is encrypted when it travels between
        your phone and our servers.
      </p>

      <h2>Your choices</h2>
      <ul>
        <li>You can see and change your details in the app.</li>
        <li>You can ask for a copy of your information.</li>
        <li>You can delete your account in the app, from Profile. If you cannot sign in, you can ask us to do it.</li>
        <li>You can complain to the Nigeria Data Protection Commission if you think we have handled your information wrongly.</li>
      </ul>

      <h2>When you delete your account</h2>
      <p>
        Your account is deleted at once: your email address, name, answers, scores, saved questions and points. It cannot be undone.
        These stay, with nothing in Edumart that connects them to you:
      </p>
      <ul>
        <li>The amount, date and reference of each payment, which we need for our accounts. Paystack, who took the payment, keeps its own records.</li>
        <li>What you wrote when you reported a problem with a question.</li>
        <li>Your account number, which is random, with the date it was deleted and any correction our staff made to your points.</li>
      </ul>

      <h2>Shared phones</h2>
      <p>If you share a phone, sign out when you finish. Signing out removes your Edumart information from that phone.</p>

      <h2>Contact</h2>
      <p>Contact details for privacy requests will be published here before launch.</p>
    </LegalPage>
  );
}
