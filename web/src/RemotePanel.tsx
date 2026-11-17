import { useCallback, useEffect, useState, type FormEvent } from "react";
import { configureRemote, fetchRemote, type RemoteStatus } from "./admin";
import { errorMessage } from "./api";
import { Button, Card } from "./ui";

const stateText: Record<RemoteStatus["state"], string> = {
  off: "Off",
  starting: "Connecting to Tailscale...",
  needs_login: "Waiting for Tailscale sign in",
  running: "Connected",
  error: "Problem",
};

export default function RemotePanel() {
  const [st, setSt] = useState<RemoteStatus | null>(null);
  const [key, setKey] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const load = useCallback(() => fetchRemote().then(setSt, (e) => setError(errorMessage(e))), []);
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    const settling = st && st.state === "running" && (!st.funnel_ok || !st.cert_ready);
    if (!st || (st.state !== "starting" && st.state !== "needs_login" && !settling)) return;
    const id = window.setInterval(() => void load(), 2000);
    return () => window.clearInterval(id);
  }, [st, load]);

  const apply = async (enabled: boolean, e?: FormEvent) => {
    e?.preventDefault();
    setError(null);
    try {
      setSt(await configureRemote(enabled, key));
      setKey("");
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  if (!st) return null;
  return (
    <Card title="Watch from anywhere">
      <dl className="mb-4 grid grid-cols-[8rem_1fr] gap-y-2">
        <dt className="text-zinc-500">Status</dt>
        <dd className={st.state === "running" && st.funnel_ok && st.cert_ready ? "text-green-400" : st.state === "error" ? "text-red-400" : "text-zinc-200"}>
          {stateText[st.state]}
        </dd>
        {st.public_url && (
          <>
            <dt className="text-zinc-500">Address</dt>
            <dd className="flex flex-wrap items-center gap-2 break-all">
              <a href={st.public_url} className="text-red-400 underline">
                {st.public_url}
              </a>
              <button
                type="button"
                className="min-h-11 rounded-full px-3 text-zinc-300 ring-1 ring-white/20"
                onClick={() => void navigator.clipboard?.writeText(st.public_url!).then(() => setCopied(true))}
              >
                {copied ? "Copied" : "Copy"}
              </button>
            </dd>
          </>
        )}
        {st.tailnet_url && (
          <>
            <dt className="text-zinc-500">Admin from your phone (with the Tailscale app)</dt>
            <dd className="break-all text-zinc-300">{st.tailnet_url}</dd>
          </>
        )}
      </dl>
      {st.login_url && (
        <p className="mb-3 text-zinc-300">
          Approve this device in Tailscale:{" "}
          <a href={st.login_url} target="_blank" rel="noreferrer" className="text-red-400 underline">
            open the sign in link
          </a>
        </p>
      )}
      {st.error && <p className="mb-3 text-amber-300">{st.error}</p>}
      {st.funnel_ok && !st.cert_ready && (
        <p className="mb-3 text-zinc-300">
          Getting the secure (HTTPS) certificate for this address. This takes up to a few minutes the first time; until then phones may
          show a "secure connection" error.
        </p>
      )}
      {st.cert_error && <p className="mb-3 text-amber-300">{st.cert_error}</p>}
      {error && <p role="alert" className="mb-3 text-red-400">{error}</p>}

      {st.enabled ? (
        <Button variant="danger" onClick={() => void apply(false)}>
          Turn off remote access
        </Button>
      ) : (
        <form onSubmit={(e) => void apply(true, e)} className="space-y-3">
          <p className="text-zinc-400">
            Paste a Tailscale auth key (from the Tailscale admin console, Settings, Keys). Only needed the first time; the drive remembers
            this device after that.
          </p>
          <input
            type="password"
            autoComplete="off"
            value={key}
            onChange={(e) => setKey(e.target.value)}
            placeholder="tskey-auth-..."
            aria-label="Tailscale auth key"
            className="min-h-11 w-full rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15"
          />
          <Button type="submit">Turn on remote access</Button>
        </form>
      )}
    </Card>
  );
}
