import { Suspense } from "react";
import { OfflineScreen } from "@/components/offline/offline-screen";

export default function OfflinePage() {
  return (
    <Suspense fallback={null}>
      <OfflineScreen />
    </Suspense>
  );
}
