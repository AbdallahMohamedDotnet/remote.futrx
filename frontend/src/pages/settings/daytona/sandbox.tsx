import { SandboxDetail } from "@/modules/daytona/ui/SandboxDetail.tsx";

/** `/settings/daytona/sandboxes/:sandboxId` */
export function DaytonaSandboxPage({ sandboxId }: { sandboxId?: string }) {
  return <SandboxDetail sandboxId={sandboxId ?? ""} />;
}
