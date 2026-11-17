import { useEffect, useState, type FormEvent } from "react";
import { ApiError, errorMessage } from "./api";
import { formatCountdown, login, secondsUntil, setup, type User } from "./auth";
import { markIntroPlayed } from "./Intro";
import { Button, Field, Logo } from "./ui";

function Shell({ children, wide = false }: { children: React.ReactNode; wide?: boolean }) {
  return (
    <main className="ambient relative flex min-h-dvh flex-col text-zinc-100">
      <header className="gutter flex h-16 items-center sm:h-20">
        <Logo className="text-2xl sm:text-3xl" />
      </header>
      <div className="flex flex-1 items-center justify-center px-4 pb-16">
        <div className={`page-in w-full ${wide ? "max-w-4xl" : "max-w-sm"}`}>{children}</div>
      </div>
    </main>
  );
}

function useCountdown(until: string | undefined) {
  const [left, setLeft] = useState(() => secondsUntil(until));
  useEffect(() => {
    setLeft(secondsUntil(until));
    if (!until) return;
    const id = window.setInterval(() => setLeft(secondsUntil(until)), 1000);
    return () => window.clearInterval(id);
  }, [until]);
  return left;
}

export function LoginScreen({ onSignedIn, pausedUntil }: { onSignedIn: (u: User) => void; pausedUntil?: string }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [until, setUntil] = useState<string | undefined>(pausedUntil);
  const [busy, setBusy] = useState(false);
  const left = useCountdown(until);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const r = await login(username, password, remember);
      markIntroPlayed(false); // play the intro on the way in
      onSignedIn(r.user);
    } catch (err) {
      setError(errorMessage(err));
      if (err instanceof ApiError && err.until) setUntil(err.until);
      setPassword("");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Shell>
      <form onSubmit={submit} className="glass space-y-4 rounded-3xl p-6 sm:p-8">
        <h2 className="text-2xl font-semibold">Sign in</h2>
        <Field
          label="Username"
          autoComplete="username"
          value={username}
          onChange={(e) => {
            setUsername(e.target.value);
            if (!pausedUntil) setUntil(undefined);
          }}
          required
          autoFocus
        />
        <Field label="Password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
        <label className="flex min-h-11 items-center gap-3 text-sm text-zinc-300">
          <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} className="size-5 accent-red-600" />
          Remember this device for 30 days
        </label>
        {error && (
          <p role="alert" className="text-sm text-red-400">
            {error}
            {left > 0 && <span className="mt-1 block font-semibold">Try again in {formatCountdown(left)}</span>}
          </p>
        )}
        <Button type="submit" disabled={busy || left > 0} className="w-full">
          {busy ? "Signing in..." : "Sign in"}
        </Button>
        <p className="text-center text-xs text-zinc-500">One sign in for the whole family. You pick who is watching next.</p>
      </form>
    </Shell>
  );
}

export { Shell as AuthShell };

export function SetupScreen({ allowedHere, onDone }: { allowedHere: boolean; onDone: (u: User) => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!allowedHere) {
    return (
      <Shell>
        <div className="glass rounded-3xl p-6 text-sm text-zinc-300">
          <h2 className="mb-2 text-lg font-semibold text-zinc-100">Almost ready</h2>
          DriveFlix needs its admin account first. Open DriveFlix in a browser on the computer the drive is plugged into to create
          it.
        </div>
      </Shell>
    );
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (password !== confirm) {
      setError("The passwords do not match.");
      return;
    }
    setBusy(true);
    try {
      const r = await setup(username, password);
      onDone(r.user);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Shell>
      <form onSubmit={submit} className="glass space-y-4 rounded-3xl p-6">
        <h2 className="text-lg font-semibold">Welcome. Create your admin account</h2>
        <p className="text-sm text-zinc-400">
          This account manages the library and the family account. Use a password of at least 12 characters; a short sentence works
          well.
        </p>
        <Field label="Username" autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} required autoFocus />
        <Field label="Password" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={12} />
        <Field label="Confirm password" type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required />
        {error && <p role="alert" className="text-sm text-red-400">{error}</p>}
        <Button type="submit" disabled={busy} className="w-full">
          {busy ? "Creating..." : "Create account"}
        </Button>
      </form>
    </Shell>
  );
}
