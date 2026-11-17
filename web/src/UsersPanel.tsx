import { useCallback, useEffect, useState, type FormEvent } from "react";
import { createViewer, fetchAuthLog, listUsers, resumeLogins, revokeSessions, updateUser } from "./admin";
import { errorMessage } from "./api";
import type { Attempt, User } from "./auth";
import { Button, Card, Field } from "./ui";

export default function UsersPanel({ me }: { me: User }) {
  const [users, setUsers] = useState<User[]>([]);
  const [log, setLog] = useState<Attempt[]>([]);
  const [paused, setPaused] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const [showLog, setShowLog] = useState(false);
  const [adding, setAdding] = useState(false);

  const load = useCallback(async () => {
    try {
      const [u, l] = await Promise.all([listUsers(), fetchAuthLog()]);
      setUsers(u);
      setLog(l.attempts);
      setPaused(l.login_paused_until);
    } catch (e) {
      setError(errorMessage(e));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const act = async (fn: () => Promise<unknown>, done: string) => {
    setError(null);
    setNote(null);
    try {
      await fn();
      setNote(done);
      await load();
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const viewers = users.filter((u) => u.role === "viewer");
  const failures = log.filter((a) => !a.success).length;

  return (
    <Card title="Accounts">
      {paused && (
        <div className="mb-4 rounded-lg bg-red-950/60 p-3 text-red-200 ring-1 ring-red-900">
          Sign in from other devices is paused after many failed attempts.
          <Button variant="plain" className="ml-3" onClick={() => void act(resumeLogins, "Sign in resumed.")}>
            Resume now
          </Button>
        </div>
      )}
      {error && <p role="alert" className="mb-3 text-red-400">{error}</p>}
      {note && <p className="mb-3 text-green-400">{note}</p>}

      <ul className="mb-5 divide-y divide-zinc-800">
        <li className="flex justify-between py-2">
          <span className="text-zinc-100">{me.username}</span>
          <span className="text-zinc-500">Admin (you)</span>
        </li>
        {viewers.map((u) => (
          <ViewerRow key={u.id} user={u} act={act} />
        ))}
      </ul>

      {viewers.length === 0 || adding ? (
        <AddViewer
          first={viewers.length === 0}
          onAdded={(name, kids) => {
            setAdding(false);
            setNote(kids ? `Kids account ${name} added. It only sees kid-safe titles.` : `Account ${name} added.`);
            void load();
          }}
          onCancel={viewers.length > 0 ? () => setAdding(false) : undefined}
        />
      ) : (
        <Button variant="plain" onClick={() => setAdding(true)}>
          Add another account
        </Button>
      )}

      <div className="mt-5 border-t border-zinc-800 pt-4">
        <button type="button" onClick={() => setShowLog(!showLog)} className="min-h-11 text-zinc-300 underline-offset-4 hover:underline">
          {showLog ? "Hide" : "Show"} sign in history ({failures} failed of the last {log.length})
        </button>
        {showLog && (
          <ul className="mt-2 max-h-80 space-y-1 overflow-y-auto text-xs">
            {log.map((a, i) => (
              <li key={i} className={a.success ? "text-zinc-400" : "text-amber-300"}>
                {new Date(a.created_at).toLocaleString()} {a.success ? "signed in" : `failed (${a.reason ?? "?"})`}: {a.username || "(blank)"}{" "}
                from {a.ip}
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}

function ViewerRow({ user, act }: { user: User; act: (fn: () => Promise<unknown>, done: string) => Promise<void> }) {
  const [resetting, setResetting] = useState(false);
  const [pw, setPw] = useState("");
  return (
    <li className="py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-zinc-100">
          {user.username}
          <span className="ml-2 text-zinc-500">
            {user.kids ? <span className="font-semibold text-sky-300">Kids</span> : "Family"}
            {user.disabled ? ", turned off" : ""}
            {user.locked_until ? ", locked" : ""}
          </span>
        </span>
        <span className="flex flex-wrap gap-2">
          <Button
            variant="plain"
            onClick={() => void act(() => updateUser(user.id, { can_download: !user.can_download }), "Saved.")}
          >
            Downloads {user.can_download ? "on" : "off"}
          </Button>
          <Button
            variant="plain"
            onClick={() =>
              void act(
                () => updateUser(user.id, { kids: !user.kids }),
                user.kids ? `${user.username} now sees everything.` : `${user.username} now only sees kid-safe titles.`,
              )
            }
          >
            {user.kids ? "Kids mode on" : "Kids mode off"}
          </Button>
          <Button variant="plain" onClick={() => setResetting(!resetting)}>
            Reset password
          </Button>
          {user.locked_until && (
            <Button variant="plain" onClick={() => void act(() => updateUser(user.id, { unlock: true }), "Unlocked.")}>
              Unlock
            </Button>
          )}
          <Button variant="plain" onClick={() => void act(() => revokeSessions(user.id), "Signed out on all devices.")}>
            Sign out everywhere
          </Button>
          <Button
            variant={user.disabled ? "plain" : "danger"}
            onClick={() => void act(() => updateUser(user.id, { disabled: !user.disabled }), user.disabled ? "Turned on." : "Turned off.")}
          >
            {user.disabled ? "Turn on" : "Turn off"}
          </Button>
        </span>
      </div>
      {resetting && (
        <form
          className="mt-3 flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            void act(() => updateUser(user.id, { password: pw }), "Password changed. They are signed out everywhere.").then(() => {
              setPw("");
              setResetting(false);
            });
          }}
        >
          <input
            type="password"
            autoComplete="new-password"
            aria-label="New password"
            placeholder="New password (12+ characters)"
            value={pw}
            onChange={(e) => setPw(e.target.value)}
            className="min-h-11 min-w-0 flex-1 rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15"
          />
          <Button type="submit">Save</Button>
        </form>
      )}
    </li>
  );
}

function AddViewer({ first, onAdded, onCancel }: { first: boolean; onAdded: (name: string, kids: boolean) => void; onCancel?: () => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [canDownload, setCanDownload] = useState(true);
  const [kids, setKids] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      await createViewer(username, password, canDownload, kids);
      setUsername("");
      setPassword("");
      onAdded(username, kids);
    } catch (err) {
      setError(errorMessage(err));
    }
  };
  return (
    <form onSubmit={submit} className="space-y-3 rounded-2xl bg-white/5 p-4 ring-1 ring-white/10">
      <h3 className="font-semibold text-zinc-200">{first ? "Add a family account" : "Add another account"}</h3>
      <Field label="Username" value={username} onChange={(e) => setUsername(e.target.value)} required />
      <Field label="Password (12+ characters)" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      <label className="flex min-h-11 items-center gap-3 text-zinc-300">
        <input type="checkbox" checked={canDownload} onChange={(e) => setCanDownload(e.target.checked)} className="size-5 accent-red-600" />
        Allow downloads for offline viewing
      </label>
      <label className="flex min-h-11 items-start gap-3 text-zinc-300">
        <input type="checkbox" checked={kids} onChange={(e) => setKids(e.target.checked)} className="mt-3 size-5 accent-sky-500" />
        <span className="pt-2.5">
          Kids account
          <span className="block text-sm text-zinc-500">
            Only shows G movies, TV-Y, TV-Y7 and TV-G shows, anything in Media\Videos\Kids, and titles you allow for kids.
          </span>
        </span>
      </label>
      {error && <p role="alert" className="text-red-400">{error}</p>}
      <div className="flex gap-2">
        <Button type="submit">Add account</Button>
        {onCancel && (
          <Button type="button" variant="plain" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  );
}
