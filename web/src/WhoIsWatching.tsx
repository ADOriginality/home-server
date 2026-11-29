import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import { ApiError, errorMessage } from "./api";
import { AuthShell } from "./AuthScreens";
import Avatar from "./Avatar";
import { formatTime } from "./player";
import {
  createProfile,
  deleteProfile,
  fetchHistory,
  fetchProfiles,
  formatMinutes,
  resetScreenTime,
  type HistoryItem,
  hueOf,
  maturityLevels,
  PALETTE,
  selectProfile,
  updateProfile,
  type Maturity,
  type Profile,
  type ProfilesState,
} from "./profiles";
import { Button, Field } from "./ui";

/**
 * "Who's watching?": the profiles under the signed in account. Picking one
 * sets who this device watches as. Grown up profiles manage the others,
 * including what each kids profile may see.
 */
export default function WhoIsWatching({
  onChosen,
  onSignOut,
  startManaging = false,
}: {
  onChosen: () => void;
  onSignOut: () => void;
  startManaging?: boolean;
}) {
  const [st, setSt] = useState<ProfilesState | null>(null);
  const [managing, setManaging] = useState(startManaging);
  const [editing, setEditing] = useState<Profile | "new" | null>(null);
  const [ask, setAsk] = useState<{ p: Profile; kind: "pin" | "password" } | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Counts wrong answers so the PIN pad starts clean after each one.
  const [tries, setTries] = useState(0);

  const load = useCallback(() => fetchProfiles().then(setSt, (e) => setError(errorMessage(e))), []);
  useEffect(() => {
    void load();
  }, [load]);

  const choose = async (p: Profile, secret: { pin?: string; password?: string } = {}) => {
    setError(null);
    if (managing) {
      setEditing(p);
      return;
    }
    if (p.locked && st?.current?.id !== p.id && !secret.pin) {
      setAsk({ p, kind: "pin" });
      return;
    }
    try {
      await selectProfile(p.id, secret);
      setAsk(null);
      onChosen();
    } catch (e) {
      setTries((n) => n + 1);
      if (e instanceof ApiError && e.code === "need_password") setAsk({ p, kind: "password" });
      else if (e instanceof ApiError && (e.code === "wrong_pin" || e.code === "wrong_password")) {
        setAsk({ p, kind: e.code === "wrong_pin" ? "pin" : "password" });
        setError(e.message);
      } else setError(errorMessage(e));
    }
  };

  if (!st) {
    return <AuthShell wide>{error ? <p className="text-center text-red-400">{error}</p> : <div className="h-64" />}</AuthShell>;
  }
  const canAdd = st.can_manage && st.profiles.length < 6;

  return (
    <AuthShell wide>
      <div className="text-center">
        <h1 className="mb-10 text-3xl font-semibold tracking-tight sm:text-5xl">{managing ? "Manage profiles" : "Who's watching?"}</h1>
        <ul className="flex flex-wrap items-start justify-center gap-5 sm:gap-8">
          {st.profiles.map((p, i) => (
            <li key={p.id} className="tile-in" style={{ ["--i" as string]: i }}>
              <button type="button" onClick={() => void choose(p)} aria-label={managing ? `Edit ${p.name}` : `Watch as ${p.name}`} className="group flex w-24 flex-col items-center gap-3 sm:w-32">
                <span className="relative transition-transform duration-300 group-hover:-translate-y-1 group-hover:scale-105 group-focus-visible:scale-105">
                  <Avatar name={p.name} kids={p.kids} color={p.color} className={`transition group-hover:ring-4 group-hover:ring-white/80 ${managing ? "opacity-60" : ""}`} />
                  {managing && (
                    <span className="absolute inset-0 flex items-center justify-center">
                      <span className="glass-pill flex size-12 items-center justify-center">
                        <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
                          <path d="M4 20h4L19 9l-4-4L4 16zM14 6l4 4" strokeLinejoin="round" />
                        </svg>
                      </span>
                    </span>
                  )}
                  {p.locked && !managing && (
                    <span className="glass-pill absolute -right-1 -bottom-1 flex size-8 items-center justify-center" title="Locked with a PIN">
                      <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                        <rect x="5" y="11" width="14" height="10" rx="2" />
                        <path d="M8 11V8a4 4 0 0 1 8 0v3" />
                      </svg>
                    </span>
                  )}
                </span>
                <span className="max-w-full truncate text-sm text-zinc-300 group-hover:text-white sm:text-base">{p.name}</span>
                {p.kids && <span className="-mt-2 text-xs text-sky-300">{maturityLevels.find((m) => m.id === p.maturity)?.label ?? "Kids"}</span>}
                {p.kids && st.can_manage && st.today_minutes && (
                  <span className="-mt-2 text-xs text-zinc-500">
                    {formatMinutes(st.today_minutes[String(p.id)] ?? 0)} today
                    {p.daily_minutes > 0 ? ` of ${formatMinutes(p.daily_minutes)}` : ""}
                  </span>
                )}
              </button>
            </li>
          ))}
          {canAdd && (
            <li className="tile-in" style={{ ["--i" as string]: st.profiles.length }}>
              <button type="button" onClick={() => setEditing("new")} className="group flex w-24 flex-col items-center gap-3 sm:w-32" aria-label="Add a profile">
                <span className="glass flex size-24 items-center justify-center rounded-[1.6rem] transition-transform duration-300 group-hover:-translate-y-1 group-hover:scale-105 sm:size-32 sm:rounded-[2rem]">
                  <svg viewBox="0 0 24 24" className="size-10 text-zinc-200" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                    <path d="M12 5v14M5 12h14" />
                  </svg>
                </span>
                <span className="text-sm text-zinc-400 group-hover:text-white sm:text-base">Add profile</span>
              </button>
            </li>
          )}
        </ul>
        {error && !ask && (
          <p role="alert" className="mt-6 text-red-400">
            {error}
          </p>
        )}
        <div className="mt-12 flex flex-col items-center gap-4">
          {st.can_manage ? (
            <button
              type="button"
              onClick={() => setManaging(!managing)}
              className="glass-pill press min-h-11 px-6 text-sm font-semibold tracking-[0.15em] text-zinc-200 uppercase hover:text-white"
            >
              {managing ? "Done" : "Manage profiles"}
            </button>
          ) : (
            <p className="text-sm text-zinc-500">A grown up profile can add or change profiles.</p>
          )}
          {st.can_manage && (
            <button type="button" onClick={onSignOut} className="min-h-11 text-sm text-zinc-500 hover:text-white">
              Sign out of this device
            </button>
          )}
        </div>
      </div>

      {editing && (
        <ProfileEditor
          profile={editing === "new" ? null : editing}
          used={st.profiles.map((p) => p.color)}
          onClose={() => setEditing(null)}
          onSaved={(next) => {
            setSt(next);
            setEditing(null);
          }}
        />
      )}
      {ask && (
        <Unlock
          key={`${ask.kind}-${tries}`}
          profile={ask.p}
          kind={ask.kind}
          error={error}
          onCancel={() => {
            setAsk(null);
            setError(null);
          }}
          onSubmit={(secret) => void choose(ask.p, ask.kind === "pin" ? { pin: secret } : { password: secret })}
        />
      )}
    </AuthShell>
  );
}

function Modal({ children, onClose, label }: { children: React.ReactNode; onClose: () => void; label: string }) {
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    // Keep keyboard focus inside the dialog, and give it back afterwards.
    if (!panel.current?.contains(document.activeElement)) panel.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      if (e.key !== "Tab" || !panel.current) return;
      const els = panel.current.querySelectorAll<HTMLElement>("button, input, select, [tabindex]:not([tabindex='-1'])");
      if (els.length === 0) return;
      const first = els[0];
      const last = els[els.length - 1];
      if (e.shiftKey && (document.activeElement === first || document.activeElement === panel.current)) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      before?.focus?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // Rendered at the top of the page so no animated parent can shift it.
  return createPortal(
    <div role="dialog" aria-modal="true" aria-label={label} className="fixed inset-0 z-50 flex items-end justify-center bg-black/60 p-3 backdrop-blur-sm sm:items-center">
      <div className="absolute inset-0" onClick={onClose} />
      <div ref={panel} tabIndex={-1} className="glass-strong pop-in relative max-h-[92dvh] outline-none w-full max-w-md overflow-y-auto rounded-3xl p-6 text-left sm:p-7" style={{ transformOrigin: "center bottom" }}>
        {children}
      </div>
    </div>,
    document.body,
  );
}

/** PIN pad for locked profiles, or the account password to leave a kids profile. */
function Unlock({
  profile,
  kind,
  error,
  onCancel,
  onSubmit,
}: {
  profile: Profile;
  kind: "pin" | "password";
  error: string | null;
  onCancel: () => void;
  onSubmit: (secret: string) => void;
}) {
  const [value, setValue] = useState("");
  const press = (d: string) => {
    if (value.length >= 4) return; // already sent: wait for the answer
    const next = value + d;
    setValue(next);
    if (next.length === 4) onSubmit(next);
  };
  // A keyboard works too.
  useEffect(() => {
    if (kind !== "pin") return;
    const onKey = (e: KeyboardEvent) => {
      if (/^[0-9]$/.test(e.key)) press(e.key);
      else if (e.key === "Backspace") setValue((v) => (v.length >= 4 ? v : v.slice(0, -1)));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });
  return (
    <Modal onClose={onCancel} label={kind === "pin" ? "Enter PIN" : "Enter password"}>
      <div className="flex flex-col items-center gap-3 text-center">
        <Avatar name={profile.name} kids={profile.kids} color={profile.color} size="sm" className="size-14 rounded-2xl" />
        <h2 className="text-xl font-semibold">{kind === "pin" ? `Enter ${profile.name}'s PIN` : "Grown ups only"}</h2>
        {kind === "password" && <p className="text-sm text-zinc-400">Enter the account password to leave the kids profile.</p>}
        {error && (
          <p role="alert" className="text-sm text-red-400">
            {error}
          </p>
        )}
      </div>
      {kind === "pin" ? (
        <>
          <div className="my-5 flex justify-center gap-3" aria-live="polite">
            {[0, 1, 2, 3].map((i) => (
              <span key={i} className={`size-4 rounded-full ${i < value.length ? "bg-white" : "bg-white/20"}`} />
            ))}
          </div>
          <div className="mx-auto grid max-w-64 grid-cols-3 gap-3">
            {["1", "2", "3", "4", "5", "6", "7", "8", "9", "", "0", "<"].map((d, i) =>
              d === "" ? (
                <span key={i} />
              ) : (
                <button
                  key={i}
                  type="button"
                  onClick={() => (d === "<" ? value.length < 4 && setValue(value.slice(0, -1)) : press(d))}
                  aria-label={d === "<" ? "Delete" : d}
                  className="glass-pill press flex size-16 items-center justify-center justify-self-center text-2xl font-semibold"
                >
                  {d === "<" ? "⌫" : d}
                </button>
              ),
            )}
          </div>
        </>
      ) : (
        <form
          className="mt-5 space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            onSubmit(value);
          }}
        >
          <Field label="Account password" type="password" autoComplete="current-password" value={value} onChange={(e) => setValue(e.target.value)} required autoFocus />
          <Button type="submit" className="w-full">
            Continue
          </Button>
        </form>
      )}
      <button type="button" onClick={onCancel} className="mt-4 block min-h-11 w-full text-center text-sm text-zinc-400 hover:text-white">
        Cancel
      </button>
    </Modal>
  );
}

/** Add or edit a profile: name, kids and maturity, color, PIN lock. */
function ProfileEditor({ profile, used, onClose, onSaved }: { profile: Profile | null; used: number[]; onClose: () => void; onSaved: (s: ProfilesState) => void }) {
  const [name, setName] = useState(profile?.name ?? "");
  const [kids, setKids] = useState(profile?.kids ?? false);
  const [maturity, setMaturity] = useState<Maturity>(profile?.maturity ?? "kids");
  // A new profile starts with a color nobody on the account has yet.
  const [color, setColor] = useState(profile?.color ?? Math.max(0, PALETTE.findIndex((_, i) => !used.includes(i))));
  const [pin, setPin] = useState("");
  const [currentPin, setCurrentPin] = useState("");
  const [limit, setLimit] = useState(profile?.daily_minutes ?? 0);
  const [history, setHistory] = useState<{ history: HistoryItem[]; today_minutes: number } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const run = async (fn: () => Promise<ProfilesState>) => {
    setBusy(true);
    setError(null);
    try {
      onSaved(await fn());
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const save = (e: FormEvent) => {
    e.preventDefault();
    void run(async () => {
      if (!profile) {
        const made = await createProfile({ name, kids, maturity, color });
        const mine = made.profiles.find((p) => p.name.toLowerCase() === name.trim().toLowerCase());
        return kids && limit > 0 && mine ? updateProfile(mine.id, { daily_minutes: limit }) : made;
      }
      const patch: Parameters<typeof updateProfile>[1] = { name, kids, maturity, color, daily_minutes: kids ? limit : 0 };
      if (!kids && pin) {
        patch.pin = pin;
        patch.current_pin = currentPin;
      }
      return updateProfile(profile.id, patch);
    });
  };

  return (
    <Modal onClose={onClose} label={profile ? `Edit ${profile.name}` : "Add a profile"}>
      <form onSubmit={save} className="space-y-5">
        <div className="flex items-center gap-4">
          <Avatar name={name || "?"} kids={kids} color={color} size="sm" className="size-16 rounded-2xl" />
          <h2 className="text-xl font-semibold">{profile ? "Edit profile" : "Add a profile"}</h2>
        </div>
        <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} maxLength={20} required autoFocus={!profile} />

        <div>
          <span className="mb-2 block text-sm text-zinc-400">Color</span>
          <div className="flex flex-wrap gap-2">
            {PALETTE.map((h, i) => (
              <button
                key={h}
                type="button"
                onClick={() => setColor(i)}
                aria-label={`Color ${i + 1}`}
                aria-pressed={color === i}
                className={`press size-11 rounded-xl ring-offset-2 ring-offset-zinc-900 ${color === i ? "ring-2 ring-white" : ""}`}
                style={{ background: `linear-gradient(150deg, hsl(${hueOf(i)} 90% 66%), hsl(${h} 80% 45%))` }}
              />
            ))}
          </div>
        </div>

        <label className="flex min-h-11 items-start gap-3 text-zinc-200">
          <input type="checkbox" checked={kids} onChange={(e) => setKids(e.target.checked)} className="mt-3 size-5 accent-sky-500" />
          <span className="pt-2.5">
            Kids profile
            <span className="block text-sm text-zinc-500">Brighter look, and only titles allowed for kids on this account.</span>
          </span>
        </label>

        {kids && (
          <fieldset className="space-y-2">
            <legend className="mb-2 text-sm text-zinc-400">What can this profile watch?</legend>
            {maturityLevels.map((m) => (
              <label
                key={m.id}
                className={`flex min-h-12 cursor-pointer items-center gap-3 rounded-2xl px-3 py-2 ring-1 transition ${maturity === m.id ? "bg-white/12 ring-white/40" : "ring-white/10 hover:bg-white/5"}`}
              >
                <input type="radio" name="maturity" checked={maturity === m.id} onChange={() => setMaturity(m.id)} className="size-5 accent-sky-500" />
                <span>
                  <span className="block font-semibold text-zinc-100">{m.label}</span>
                  <span className="block text-xs text-zinc-400">{m.detail}</span>
                </span>
              </label>
            ))}
            <label className="mt-3 block text-sm">
              <span className="mb-1 block text-zinc-400">Screen time each day</span>
              <select
                value={limit}
                onChange={(e) => setLimit(Number(e.target.value))}
                className="min-h-12 w-full rounded-xl bg-black/30 px-3 text-zinc-100 ring-1 ring-white/15"
              >
                {[0, 30, 45, 60, 90, 120, 180, 240].map((m) => (
                  <option key={m} value={m}>
                    {m === 0 ? "No limit" : formatMinutes(m)}
                  </option>
                ))}
              </select>
            </label>
            <p className="pt-1 text-xs text-zinc-500">
              Videos in Media\Videos\Kids are always allowed. To allow or hide one movie or show, open it from a grown up profile and use Manage this
              title.
            </p>
          </fieldset>
        )}

        {profile && !kids && (
          <div>
            <span className="mb-2 block text-sm text-zinc-400">
              {profile.locked ? "This profile is locked with a PIN." : "Lock this profile with a PIN so kids cannot open it."}
            </span>
            <div className="flex flex-wrap gap-2">
              {profile.locked && (
                <input
                  inputMode="numeric"
                  maxLength={4}
                  placeholder="Current PIN"
                  aria-label="Current PIN"
                  value={currentPin}
                  onChange={(e) => setCurrentPin(e.target.value.replace(/\D/g, "").slice(0, 4))}
                  className="min-h-12 w-36 rounded-xl bg-black/30 px-3.5 text-center text-lg text-zinc-100 ring-1 ring-white/15 focus:ring-2 focus:ring-red-500 focus:outline-none"
                />
              )}
              <input
                inputMode="numeric"
                pattern="[0-9]{4}"
                maxLength={4}
                placeholder={profile.locked ? "New PIN" : "4 digit PIN"}
                aria-label="PIN"
                value={pin}
                onChange={(e) => setPin(e.target.value.replace(/\D/g, "").slice(0, 4))}
                className="min-h-12 w-36 rounded-xl bg-black/30 px-3.5 text-center text-lg tracking-[0.4em] text-zinc-100 ring-1 ring-white/15 focus:ring-2 focus:ring-red-500 focus:outline-none"
              />
              {profile.locked && (
                <Button type="button" variant="plain" disabled={busy || currentPin.length !== 4} onClick={() => void run(() => updateProfile(profile.id, { pin: "", current_pin: currentPin }))}>
                  Remove PIN
                </Button>
              )}
            </div>
          </div>
        )}

        {profile && (
          <div className="rounded-2xl bg-white/5 p-3 ring-1 ring-white/10">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-sm text-zinc-300">What {profile.name} has watched</span>
              <span className="flex gap-2">
                {profile.kids && profile.daily_minutes > 0 && (
                  <Button type="button" variant="plain" disabled={busy} onClick={() => void run(() => resetScreenTime(profile.id))}>
                    Give more time today
                  </Button>
                )}
                <Button
                  type="button"
                  variant="plain"
                  onClick={() => (history ? setHistory(null) : void fetchHistory(profile.id).then(setHistory, (e) => setError(errorMessage(e))))}
                >
                  {history ? "Hide" : "Show"}
                </Button>
              </span>
            </div>
            {history && (
              <>
                <p className="mt-2 text-xs text-zinc-500">Today: {formatMinutes(history.today_minutes)}</p>
                {history.history.length === 0 && <p className="mt-2 text-sm text-zinc-500">Nothing yet.</p>}
                <ul className="mt-2 max-h-56 space-y-2 overflow-y-auto text-sm">
                  {history.history.map((h) => (
                    <li key={h.file_id} className="flex items-baseline justify-between gap-3">
                      <span className="min-w-0 truncate text-zinc-200">{h.label || "A video that was removed"}</span>
                      <span className="shrink-0 text-xs text-zinc-500">
                        {h.completed ? "finished" : formatTime(h.position_s)}, {new Date(h.watched_at).toLocaleDateString()}
                      </span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </div>
        )}

        {error && (
          <p role="alert" className="text-sm text-red-400">
            {error}
          </p>
        )}
        <div className="flex flex-wrap gap-2 pt-1">
          <Button type="submit" disabled={busy || (pin !== "" && pin.length !== 4)}>
            {profile ? "Save" : "Add profile"}
          </Button>
          <Button type="button" variant="plain" onClick={onClose}>
            Cancel
          </Button>
          {profile && (
            <Button
              type="button"
              variant="danger"
              className="ml-auto"
              disabled={busy}
              onClick={() => {
                if (confirm(`Delete ${profile.name}? Their progress and My List go with it.`)) void run(() => deleteProfile(profile.id));
              }}
            >
              Delete
            </Button>
          )}
        </div>
      </form>
    </Modal>
  );
}
