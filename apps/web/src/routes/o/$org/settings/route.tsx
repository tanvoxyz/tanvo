// The settings area: its pages, under the console's sidebar showing the
// settings' sections (components/settings-nav.ts).
import { createFileRoute, Outlet } from "@tanstack/react-router";

export const Route = createFileRoute("/o/$org/settings")({
  component: SettingsLayout,
});

function SettingsLayout() {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <Outlet />
    </div>
  );
}
