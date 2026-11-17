import { useEffect, useState, type FormEvent } from "react";
import { ApiError, errorMessage } from "./api";
import { formatCountdown, login, secondsUntil, setup, type User } from "./auth";
import Avatar from "./Avatar";
import { markIntroPlayed } from "./Intro";
import { forgetProfile, listProfiles, rememberProfile, type Profile } from "./profiles";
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
  const [profiles, setProfiles] = useState<Profile[]>(() => listProfiles());
  const [mode, setMode] = useState<"pick" | "password" | "form">(() => (listProfiles().length > 0 ? "pick" : "form"));
  const [managing, setManaging] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [until, setUntil] = useState<string | undefined>(pausedUntil);
  const [busy, setBusy] = useState(false);
  const left = useCountdown(until);
  const picked = profiles.find((p) => p.username === username);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const r = await login(username, password, remember);
      if (remember) rememberProfile({ username: r.user.username, kids: r.user.kids });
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

  const back = () => {
    setMode(profiles.length > 0 ? "pick" : "form");
    setUsername("");
    setPassword("");
    setError(null);
  };

  const errorBox = error && (
    <p role="alert" className="text-sm text-red-400">
      {error}
      {left > 0 && <span className="mt-1 block font-semibold">Try again in {formatCountdown(left)}</span>}
    </p>
  );

  if (mode === "pick") {
    return (
      <Shell wide>
        <div className="text-center">
          <h1 className="mb-10 text-3xl font-semibold tracking-tight sm:text-5xl">{managing ? "Manage profiles" : "Who's watching?"}</h1>
          <ul className="flex flex-wrap items-start justify-center gap-5 sm:gap-8">
            {profiles.map((p, i) => (
              <li key={p.username} className="tile-in" style={{ ["--i" as string]: i }}>
                <button
                  type="button"
                  onClick={() => {
                    if (managing) {
                      forgetProfile(p.username);
                      const next = listProfiles();
                      setProfiles(next);
                      if (next.length === 0) {
                        setManaging(false);
                        setMode("form");
                      }
                      return;
                    }
                    setUsername(p.username);
                    setMode("password");
                  }}
                  aria-label={managing ? `Remove ${p.username} from this device` : `Watch as ${p.username}`}
                  className="group flex w-24 flex-col items-center gap-3 sm:w-32"
                >
                  <span className="relative transition-transform duration-300 group-hover:-translate-y-1 group-hover:scale-105 group-focus-visible:scale-105">
                    <Avatar name={p.username} kids={p.kids} hue={p.hue} className={`ring-0 transition group-hover:ring-4 group-hover:ring-white/80 ${managing ? "opacity-60" : ""}`} />
                    {managing && (
                      <span className="absolute inset-0 flex items-center justify-center">
                        <span className="glass-pill flex size-12 items-center justify-center text-2xl">×</span>
                      </span>
                    )}
                  </span>
                  <span className="max-w-full truncate text-sm text-zinc-300 group-hover:text-white sm:text-base">{p.username}</span>
                </button>
              </li>
            ))}
            {!managing && (
              <li className="tile-in" style={{ ["--i" as string]: profiles.length }}>
                <button type="button" onClick={() => setMode("form")} className="group flex w-24 flex-col items-center gap-3 sm:w-32" aria-label="Sign in with another account">
                  <span className="glass flex size-24 items-center justify-center rounded-[1.6rem] transition-transform duration-300 group-hover:-translate-y-1 group-hover:scale-105 sm:size-32 sm:rounded-[2rem]">
                    <svg viewBox="0 0 24 24" className="size-10 text-zinc-200" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                      <path d="M12 5v14M5 12h14" />
                    </svg>
                  </span>
                  <span className="text-sm text-zinc-400 group-hover:text-white sm:text-base">Other account</span>
                </button>
              </li>
            )}
          </ul>
          <button
            type="button"
            onClick={() => setManaging(!managing)}
            className="glass-pill press mt-12 min-h-11 px-6 text-sm font-semibold tracking-[0.15em] text-zinc-200 uppercase hover:text-white"
          >
            {managing ? "Done" : "Manage profiles"}
          </button>
          {managing && <p className="mt-4 text-sm text-zinc-500">Tap a profile to remove it from this device. The account itself is not changed.</p>}
        </div>
      </Shell>
    );
  }

  if (mode === "password" && picked) {
    return (
      <Shell>
        <form onSubmit={submit} className="flex flex-col items-center gap-5">
          <div className="pop-in flex flex-col items-center gap-3" style={{ transformOrigin: "center" }}>
            <Avatar name={picked.username} kids={picked.kids} hue={picked.hue} />
            <h1 className="text-2xl font-semibold">{picked.username}</h1>
          </div>
          <div className="glass w-full space-y-4 rounded-3xl p-6">
            <Field label="Password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required autoFocus />
            <label className="flex min-h-11 items-center gap-3 text-sm text-zinc-300">
              <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} className="size-5 accent-red-600" />
              Remember this device for 30 days
            </label>
            {errorBox}
            <Button type="submit" disabled={busy || left > 0} className="w-full">
              {busy ? "Signing in..." : "Sign in"}
            </Button>
          </div>
          <button type="button" onClick={back} className="min-h-11 text-sm text-zinc-400 hover:text-white">
            Not you? Choose another profile
          </button>
        </form>
      </Shell>
    );
  }

  return (
    <Shell>
      <form onSubmit={submit} className="glass space-y-4 rounded-3xl p-6">
        <h2 className="text-xl font-semibold">Sign in</h2>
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
        {errorBox}
        <Button type="submit" disabled={busy || left > 0} className="w-full">
          {busy ? "Signing in..." : "Sign in"}
        </Button>
        {profiles.length > 0 && (
          <button type="button" onClick={back} className="block min-h-11 w-full text-center text-sm text-zinc-400 hover:text-white">
            Back to profiles
          </button>
        )}
      </form>
    </Shell>
  );
}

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
