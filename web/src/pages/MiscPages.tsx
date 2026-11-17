import { useEffect, useState } from "react";
import AccountPanel from "../AccountPanel";
import type { User } from "../auth";
import { fetchHealth, type Health } from "../health";
import LibraryPanel from "../LibraryPanel";
import RemotePanel from "../RemotePanel";
import SettingsPanel from "../SettingsPanel";
import StatusPanel from "../StatusPanel";
import { Card } from "../ui";
import UsersPanel from "../UsersPanel";

function Page({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="gutter flex flex-col items-center gap-6 pt-20 pb-16 sm:pt-24">
      <h1 className="w-full max-w-3xl text-2xl font-bold sm:text-3xl">{title}</h1>
      {children}
    </div>
  );
}

export function AdminPage({ me }: { me: User }) {
  return (
    <Page title="Admin">
      <StatusPanel />
      <RemotePanel />
      <LibraryPanel />
      <UsersPanel me={me} />
      <SettingsPanel />
    </Page>
  );
}

export function AccountPage({ me, onSignOut }: { me: User; onSignOut: () => void }) {
  return (
    <Page title="Account">
      <Card title={me.username}>
        <p className="mb-4 text-zinc-400">{me.role === "admin" ? "Admin account" : me.kids ? "Kids account" : "Family account"}</p>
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
