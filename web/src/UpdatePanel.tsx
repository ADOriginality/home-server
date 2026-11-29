import { useEffect, useRef, useState } from "react";
import { errorMessage } from "./api";
import { fetchHealth } from "./health";
import { formatBytes } from "./offline";
import { Button, Card } from "./ui";
import { checkUpdate, fetchUpdate, installUpdate, noteLines, restartStep, type UpdateStatus } from "./update";

type Phase = "idle" | "working" | "restarting" | "slow";

export default function UpdatePanel() {
  const [st, setSt] = useState<UpdateStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [checking, setChecking] = useState(false);
  const [phase, setPhase] = useState<Phase>("idle");
  const target = useRef(0);

  useEffect(() => {
    fetchUpdate().then(setSt, (e) => setError(errorMessage(e)));
  }, []);

  // While downloading: follow the progress. The server restarts by itself
  // once the download is checked, so a failed request means it has begun.
  useEffect(() => {
    if (phase !== "working") return;
    const id = window.setInterval(() => {
      fetchUpdate().then(
        (s) => {
          setSt(s);
          if (s.state === "failed") setPhase("idle");
          if (s.state === "ready") setPhase("restarting");
        },
        () => setPhase("restarting"),
      );
    }, 1000);
    return () => window.clearInterval(id);
  }, [phase]);

  // While restarting: wait for the new version to answer, then reload so
  // the page itself is the new one.
  useEffect(() => {
    if (phase !== "restarting" && phase !== "slow") return;
    let sawDown = false;
    const started = Date.now();
    const id = window.setInterval(() => {
      fetchHealth().then(
        (h) => h.version,
        () => "",
      ).then((version) => {
        if (!version) sawDown = true;
        const step = restartStep(version, target.current, sawDown);
        if (step === "done") window.location.reload();
        else if (step === "went_back") {
          setPhase("idle");
          fetchUpdate().then(setSt, () => undefined);
        } else if (Date.now() - started > 150_000) setPhase("slow");
      });
    }, 1500);
    return () => window.clearInterval(id);
  }, [phase]);

  if (error && !st) return null;
  if (!st) return null;

  const busy = phase !== "idle";
  const pct = Math.round((st.progress ?? 0) * 100);

  return (
    <Card
      title="Updates"
      actions={
        st.supported && !busy ? (
          <Button
            variant="plain"
            disabled={checking}
            onClick={() => {
              setChecking(true);
              setError(null);
              checkUpdate()
                .then(setSt, (e) => setError(errorMessage(e)))
                .finally(() => setChecking(false));
            }}
          >
            {checking ? "Checking..." : "Check now"}
          </Button>
        ) : undefined
      }
    >
      {st.rolled_back && (
        <p className="mb-3 rounded-lg bg-amber-950/60 p-3 text-amber-200 ring-1 ring-amber-900">{st.rolled_back}</p>
      )}
      {!st.supported ? (
        <p className="text-zinc-400">This is a development build ({st.current}), so it does not update itself.</p>
      ) : phase === "restarting" || phase === "slow" ? (
        <div role="status">
          <p className="text-zinc-200">Restarting into build {target.current}. This page reloads by itself, usually within a minute.</p>
          {phase === "slow" && (
            <p className="mt-2 text-amber-300">
              This is taking longer than usual. If DriveFlix does not come back, start DriveFlix.exe on the drive again. The previous version is kept next to it as DriveFlix.exe.old.
            </p>
          )}
        </div>
      ) : phase === "working" ? (
        <div role="status">
          <p className="text-zinc-200">Downloading build {target.current}: {pct}%</p>
          <div className="mt-2 h-1.5 w-full max-w-xs rounded bg-zinc-800">
            <div className="h-1.5 rounded bg-red-500 transition-[width]" style={{ width: `${pct}%` }} />
          </div>
          <p className="mt-2 text-zinc-500">Watching keeps working until the restart.</p>
        </div>
      ) : st.available ? (
        <>
          <p className="text-zinc-200">
            Build {st.latest} is ready to install{st.size_bytes ? ` (${formatBytes(st.size_bytes)})` : ""}. You have build {st.build}.
          </p>
          {st.notes && (
            <div className="mt-3 max-h-64 overflow-auto rounded-xl bg-black/30 p-3 ring-1 ring-white/10">
              {noteLines(st.notes).map((l, i) =>
                l.kind === "heading" ? (
                  <p key={i} className="mt-2 font-semibold text-zinc-200 first:mt-0">{l.text}</p>
                ) : l.kind === "item" ? (
                  <p key={i} className="pl-3 text-zinc-400">• {l.text}</p>
                ) : (
                  <p key={i} className="text-zinc-400">{l.text}</p>
                ),
              )}
            </div>
          )}
          <div className="mt-4 flex flex-wrap items-center gap-3">
            <Button
              onClick={() => {
                if (!confirm(`Install build ${st.latest} now? DriveFlix restarts, so anyone watching is paused for about a minute.`)) return;
                target.current = st.latest ?? 0;
                setError(null);
                installUpdate().then(
                  (s) => {
                    setSt(s);
                    setPhase("working");
                  },
                  (e) => setError(errorMessage(e)),
                );
              }}
            >
              Update now
            </Button>
            <span className="text-zinc-500">Nothing installs until you press this.</span>
          </div>
        </>
      ) : (
        <p className="text-zinc-300">
          You have the latest version (build {st.build}).
          {st.checked_at ? <span className="text-zinc-500"> Last checked {new Date(st.checked_at).toLocaleString()}.</span> : null}
        </p>
      )}
      {(st.error || error) && phase === "idle" && <p className="mt-3 text-red-400">{error ?? st.error}</p>}
    </Card>
  );
}
