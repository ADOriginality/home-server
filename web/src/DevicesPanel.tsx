import { useEffect, useState } from "react";
import { errorMessage } from "./api";
import { describeDevice, fetchDevices, signOutDevice, type Device } from "./profiles";
import { Button, Card } from "./ui";

/** Where this account is signed in, with a way to sign a device out. */
export default function DevicesPanel() {
  const [devices, setDevices] = useState<Device[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    fetchDevices().then(setDevices, (e) => setError(errorMessage(e)));
  }, []);
  return (
    <Card title="Signed in devices">
      {error && <p className="mb-2 text-red-400">{error}</p>}
      {!devices && !error && <p className="text-zinc-500">Loading...</p>}
      <ul className="divide-y divide-white/10">
        {devices?.map((d) => (
          <li key={d.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
            <span className="min-w-0">
              <span className="block text-zinc-100">
                {describeDevice(d.user_agent)}
                {d.current && <span className="ml-2 rounded-full bg-green-500/20 px-2 py-0.5 text-xs text-green-300">This device</span>}
              </span>
              <span className="block text-xs text-zinc-500">
                {d.profile ? `Watching as ${d.profile}. ` : ""}Last used {new Date(d.last_seen_at).toLocaleString()}
                {d.ip ? ` from ${d.ip}` : ""}
              </span>
            </span>
            {!d.current && (
              <Button variant="plain" onClick={() => void signOutDevice(d.id).then(setDevices, (e) => setError(errorMessage(e)))}>
                Sign out
              </Button>
            )}
          </li>
        ))}
      </ul>
      <p className="mt-2 text-xs text-zinc-500">See a device you do not know? Sign it out, then change your password below.</p>
    </Card>
  );
}
