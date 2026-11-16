import { useEffect, useState } from "react";
import AccountPanel from "../AccountPanel";
import type { User } from "../auth";
import { fetchHealth, formatUptime, type Health } from "../health";
import LibraryPanel from "../LibraryPanel";
import RemotePanel from "../RemotePanel";
import { Card } from "../ui";
import UsersPanel from "../UsersPanel";

function Page({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-6 px-4 pt-4 pb-12">
      <h1 className="w-full max-w-2xl text-2xl font-bold">{title}</h1>
      {children}
    </div>
  );
}

export function AdminPage({ me }: { me: User }) {
  const [health, setHealth] = useState<Health | null>(null);
  useEffect(() => {
    fetchHealth().then(setHealth, () => undefined);
  }, []);
  return (
    <Page title="Admin">
      {health && (
        <Card title="Server status">
          <dl className="grid grid-cols-2 gap-y-2">
            <dt className="text-zinc-500">Status</dt>
            <dd className={health.status === "ok" ? "text-green-400" : "text-amber-400"}>{health.status === "ok" ? "Running" : "Needs attention"}</dd>
            <dt className="text-zinc-500">Version</dt>
            <dd>{health.version}</dd>
            <dt className="text-zinc-500">Up for</dt>
            <dd>{formatUptime(health.uptime_s)}</dd>
            <dt className="text-zinc-500">Database</dt>
            <dd>
              {health.database} (schema {health.schema_version})
            </dd>
            <dt className="text-zinc-500">ffmpeg</dt>
            <dd>{health.ffmpeg && health.ffprobe ? "Found" : "Missing from bin folder"}</dd>
          </dl>
        </Card>
      )}
      <RemotePanel />
      <LibraryPanel />
      <UsersPanel me={me} />
    </Page>
  );
}

export function AccountPage({ me, onSignOut }: { me: User; onSignOut: () => void }) {
  return (
    <Page title="Account">
      <Card title={me.username}>
        <p className="mb-4 text-zinc-400">{me.role === "admin" ? "Admin account" : "Family account"}</p>
        <button type="button" onClick={onSignOut} className="min-h-11 rounded-lg bg-zinc-800 px-4 font-semibold ring-1 ring-zinc-700 hover:bg-zinc-700">
          Sign out
        </button>
      </Card>
      <AccountPanel />
    </Page>
  );
}

export function AboutPage() {
  const [health, setHealth] = useState<Health | null>(null);
  useEffect(() => {
    fetchHealth().then(setHealth, () => undefined);
  }, []);
  return (
    <Page title="About DriveFlix">
      <Card title="DriveFlix">
        <p className="text-zinc-300">Version {health?.version ?? "..."}</p>
        <p className="mt-2 text-zinc-400">A personal media server that runs from one external drive.</p>
      </Card>
      <Card title="Movie and show information">
        <p className="text-zinc-300">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
        <p className="mt-2 text-zinc-400">Posters, descriptions and cast come from The Movie Database (themoviedb.org).</p>
      </Card>
      <Card title="Open source licenses">
        <ul className="list-disc space-y-2 pl-5 text-zinc-400">
          <li>FFmpeg (ffmpeg.exe, ffprobe.exe in the bin folder) is licensed under the GNU GPL; its license is in bin\ffmpeg-LICENSE.txt.</li>
          <li>Go standard library, chi, modernc.org/sqlite, yaml.v3 and golang.org/x/crypto: BSD and MIT style licenses.</li>
          <li>Tailscale (tsnet, remote access): BSD 3-Clause license.</li>
          <li>React, Vite and Tailwind CSS: MIT license.</li>
        </ul>
      </Card>
    </Page>
  );
}

export function DownloadsPage() {
  return (
    <Page title="Downloads">
      <Card title="Watching without internet">
        <p className="text-zinc-400">Downloading movies and episodes for offline viewing is coming in a later update.</p>
      </Card>
    </Page>
  );
}
