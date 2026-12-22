import type { Metadata } from "next";
import { Staff } from "@/components/admin/staff";

export const metadata: Metadata = { title: "Staff" };

export default function StaffPage() {
  return <Staff />;
}
