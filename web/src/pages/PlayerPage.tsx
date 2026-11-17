import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../api";
import { PlayIcon } from "../Cards";
import { fetchPlayback, saveProgress, type Playback } from "../catalog";
import { attachStream } from "../hls";
import { detectCaps, formatTime, keyAction, loadPrefs, pickSubtitle, savePrefs, shouldSave, showNextCard, SPEEDS } from "../player";
import { navigate } from "../router";
import { useUser } from "../userContext";

function browserCaps(): string {
  const v = document.createElement("video");
  return detectCaps((t) => v.canPlayType(t), v.canPlayType("application/vnd.apple.mpegurl") !== "", "MediaSource" in window);
}

type FsVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void };

const pipSupported = typeof document !== "undefined" && "pictureInPictureEnabled" in document && document.pictureInPictureEnabled;

export default function PlayerPage({ fileId }: { fileId: number }) {
  const [pb, setPb] = useState<Playback | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [askResume, setAskResume] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [captions, setCaptions] = useState<string>("off");
  const [menu, setMenu] = useState<"" | "subs" | "speed">("");
  const [speed, setSpeed] = useState(1);
  const kids = !!useUser()?.kids;
  const [controls, setControls] = useState(true);
  const [buffering, setBuffering] = useState(false);
  const video = useRef<FsVideo>(null);
  const box = useRef<HTMLDivElement>(null);
  const lastSaved = useRef<number | null>(null);
  const hideTimer = useRef<number | undefined>(undefined);

  useEffect(() => {
    let live = true;
    setPb(null);
    setError(null);
    lastSaved.current = null;
    fetchPlayback(fileId, browserCaps()).then(
      (p) => {
        if (!live) return;
        setPb(p);
        setAskResume(p.resume_s > 0);
        setCaptions(pickSubtitle(p.subtitles, loadPrefs().subtitles));
      },
      (e) => live && setError(errorMessage(e)),
    );
    return () => {
      live = false;
    };
  }, [fileId]);

  // Attach the stream (direct file, or HLS for converted playback).
  useEffect(() => {
    const v = video.current;
    if (!v || !pb?.url) return;
    return attachStream(v, pb.url, pb.mode !== "direct", (msg) => setError(msg));
  }, [pb]);

  const save = useCallback(
    (keepalive = false) => {
      const v = video.current;
      if (!v || !pb || !(v.currentTime > 0)) return;
      lastSaved.current = v.currentTime;
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : pb.file.duration_s;
      void saveProgress(pb.file.id, v.currentTime, dur, keepalive).catch(() => undefined);
    },
    [pb],
  );

  // Save when leaving the page or closing the tab.
  useEffect(() => {
    const onHide = () => save(true);
    window.addEventListener("pagehide", onHide);
    return () => {
      window.removeEventListener("pagehide", onHide);
      onHide();
    };
  }, [save]);

  // Show the chosen subtitle track.
  useEffect(() => {
    const v = video.current;
    if (!v || !pb) return;
    const apply = () => {
      for (let i = 0; i < v.textTracks.length; i++) {
        const tr = v.textTracks[i];
        tr.mode = tr.id === captions || tr.label === pb.subtitles.find((s) => s.id === captions)?.label ? "showing" : "disabled";
      }
    };
    apply();
    v.textTracks.addEventListener?.("addtrack", apply);
    return () => v.textTracks.removeEventListener?.("addtrack", apply);
  }, [captions, pb]);

  // Start at the volume used last time on this device.
  useEffect(() => {
    const v = video.current;
    if (!v || !pb) return;
    const prefs = loadPrefs();
    v.volume = prefs.volume;
    v.muted = prefs.muted;
  }, [pb]);

  useEffect(() => {
    if (video.current) video.current.playbackRate = speed;
  }, [speed, pb]);

  const chooseCaptions = useCallback(
    (id: string) => {
      setCaptions(id);
      const s = pb?.subtitles.find((x) => x.id === id);
      savePrefs({ subtitles: id === "off" || !s ? "off" : (s.language ?? "") });
    },
    [pb],
  );

  const pip = useCallback(() => {
    const v = video.current;
    if (!v) return;
    if (document.pictureInPictureElement) void document.exitPictureInPicture().catch(() => undefined);
    else void v.requestPictureInPicture?.().catch(() => undefined);
  }, []);

  const poke = useCallback(() => {
    setControls(true);
    window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      if (video.current && !video.current.paused) setControls(false);
    }, 3000);
  }, []);

  const toggle = useCallback(() => {
    const v = video.current;
    if (!v) return;
    if (v.paused) void v.play().catch(() => undefined);
    else v.pause();
  }, []);

  const seekBy = (d: number) => {
    const v = video.current;
    if (v) v.currentTime = Math.max(0, Math.min((v.duration || 0) - 1, v.currentTime + d));
  };

  const fullscreen = useCallback(() => {
    const v = video.current;
    if (document.fullscreenElement) void document.exitFullscreen();
    else if (box.current?.requestFullscreen) void box.current.requestFullscreen().catch(() => v?.webkitEnterFullscreen?.());
    else v?.webkitEnterFullscreen?.(); // iPhone
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement && e.target.type !== "range") return;
      const v = video.current;
      const a = keyAction(e.key);
      if (!a || !v) return;
      e.preventDefault();
      poke();
      switch (a) {
        case "toggle":
          toggle();
          break;
        case "back10":
          seekBy(-10);
          break;
        case "fwd10":
          seekBy(10);
          break;
        case "volUp":
          v.volume = Math.min(1, v.volume + 0.1);
          break;
        case "volDown":
          v.volume = Math.max(0, v.volume - 0.1);
          break;
        case "mute":
          v.muted = !v.muted;
          break;
        case "fullscreen":
          fullscreen();
          break;
        case "captions":
          chooseCaptions(captions !== "off" ? "off" : (pb?.subtitles.find((s) => !s.forced) ?? pb?.subtitles[0])?.id ?? "off");
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [toggle, fullscreen, poke, pb, captions, chooseCaptions]);

  const back = () => {
    save();
    if (pb?.file.title_id) navigate(`/title/${pb.file.title_id}`);
    else history.back();
  };

  if (error) {
    return (
      <div className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-black p-8 text-center text-zinc-200">
        <p className="max-w-md">{error}</p>
        <button type="button" onClick={() => history.back()} className="min-h-11 rounded-md bg-zinc-800 px-5">
          Go back
        </button>
      </div>
    );
  }
  if (!pb) return <div className="min-h-dvh bg-black" />;

  if (!pb.url) {
    return (
      <div className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-black p-8 text-center text-zinc-200">
        <h1 className="text-xl font-semibold">{pb.label}</h1>
        <p className="max-w-md text-zinc-400">
          Browsers cannot play this file as it is ({pb.reason}). Convert it to MP4 with HandBrake (H.264 video, AAC audio), put the MP4
          in the same folder, and it will play here.
        </p>
        <button type="button" onClick={back} className="min-h-11 rounded-md bg-zinc-800 px-5">
          Go back
        </button>
      </div>
    );
  }

  const nextCard = showNextCard(time, duration, !!pb.next);

  return (
    <div
      ref={box}
      className={`fixed inset-0 z-50 bg-black ${controls ? "" : "cursor-none"}`}
      onMouseMove={poke}
      onTouchStart={poke}
    >
      <video
        ref={video}
        className="size-full"
        poster={pb.file.thumb_url ?? pb.file.backdrop_url}
        playsInline
        autoPlay={!askResume}
        preload="auto"
        onClick={toggle}
        onPlay={() => {
          setPlaying(true);
          poke();
        }}
        onPause={() => {
          setPlaying(false);
          setControls(true);
          save();
        }}
        onWaiting={() => setBuffering(true)}
        onPlaying={() => setBuffering(false)}
        onCanPlay={() => setBuffering(false)}
        onLoadedMetadata={(e) => setDuration(e.currentTarget.duration || pb.file.duration_s)}
        onDurationChange={(e) => Number.isFinite(e.currentTarget.duration) && setDuration(e.currentTarget.duration)}
        onTimeUpdate={(e) => {
          const t = e.currentTarget.currentTime;
          setTime(t);
          if (shouldSave(lastSaved.current, t)) save();
        }}
        onVolumeChange={(e) => {
          setVolume(e.currentTarget.volume);
          setMuted(e.currentTarget.muted);
          savePrefs({ volume: e.currentTarget.volume, muted: e.currentTarget.muted });
        }}
        onRateChange={(e) => setSpeed(e.currentTarget.playbackRate)}
        onEnded={() => {
          save();
          if (pb.next) navigate(`/watch/${pb.next.file_id}`, { replace: true });
        }}
      >
        {pb.subtitles.map((s) => (
          <track key={s.id} id={s.id} kind="subtitles" src={s.url} label={s.label} srcLang={s.language || undefined} />
        ))}
      </video>

      {buffering && !askResume && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <div className="size-14 rounded-full border-4 border-white/20 border-t-white motion-safe:animate-spin" />
        </div>
      )}

      {askResume && (
        <div className="absolute inset-0 flex items-center justify-center bg-black/70">
          <div className="space-y-3 text-center">
            <p className="text-lg font-semibold">{pb.label}</p>
            <button
              type="button"
              autoFocus
              className="flex min-h-12 w-64 items-center justify-center gap-2 rounded-md bg-white font-semibold text-black"
              onClick={() => {
                setAskResume(false);
                if (video.current) {
                  video.current.currentTime = pb.resume_s;
                  void video.current.play().catch(() => undefined);
                }
              }}
            >
              <PlayIcon className="size-5" /> Resume from {formatTime(pb.resume_s)}
            </button>
            <button
              type="button"
              className="min-h-12 w-64 rounded-md bg-zinc-700 font-semibold"
              onClick={() => {
                setAskResume(false);
                if (video.current) {
                  video.current.currentTime = 0;
                  void video.current.play().catch(() => undefined);
                }
              }}
            >
              Start over
            </button>
          </div>
        </div>
      )}

      {nextCard && pb.next && (
        <button
          type="button"
          onClick={() => navigate(`/watch/${pb.next!.file_id}`, { replace: true })}
          className="absolute right-4 bottom-28 rounded-lg bg-zinc-900/90 px-5 py-3 text-left ring-1 ring-zinc-600 hover:bg-zinc-800 sm:right-8"
        >
          <span className="block text-xs text-zinc-400">Up next in {Math.max(0, Math.ceil(duration - time))}s</span>
          <span className="font-semibold">{pb.next.label}</span>
        </button>
      )}

      <div className={`absolute inset-0 flex flex-col justify-between motion-safe:transition-opacity ${controls || !playing ? "opacity-100" : "pointer-events-none opacity-0"}`}>
        <div className="flex items-center gap-3 bg-gradient-to-b from-black/80 to-transparent p-3 sm:p-5">
          <button type="button" onClick={back} aria-label="Back" className="flex size-11 items-center justify-center rounded-full hover:bg-white/10">
            <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
              <path d="M15 18l-6-6 6-6" />
            </svg>
          </button>
          <h1 className="truncate font-semibold">{pb.label}</h1>
        </div>

        <div className="bg-gradient-to-t from-black/90 to-transparent p-3 sm:p-5">
          <input
            type="range"
            aria-label="Seek"
            min={0}
            max={duration || 0}
            step={1}
            value={Math.min(time, duration || 0)}
            onChange={(e) => {
              if (video.current) video.current.currentTime = Number(e.target.value);
            }}
            className="h-11 w-full cursor-pointer accent-red-600"
          />
          <div className="flex flex-wrap items-center gap-1 sm:gap-2">
            <CtrlButton big={kids} label={playing ? "Pause" : "Play"} onClick={toggle}>
              {playing ? (
                <path d="M7 5h3v14H7zM14 5h3v14h-3z" fill="currentColor" />
              ) : (
                <path d="M8 5.14v13.72a1 1 0 0 0 1.5.86l11.04-6.86a1 1 0 0 0 0-1.72L9.5 4.28A1 1 0 0 0 8 5.14z" fill="currentColor" />
              )}
            </CtrlButton>
            <CtrlButton big={kids} label="Back 10 seconds" onClick={() => seekBy(-10)}>
              <text x="12" y="16" textAnchor="middle" fontSize="9" fill="currentColor">-10</text>
              <path d="M4 12a8 8 0 1 0 3-6.2" fill="none" stroke="currentColor" strokeWidth="1.5" />
            </CtrlButton>
            <CtrlButton big={kids} label="Forward 10 seconds" onClick={() => seekBy(10)}>
              <text x="12" y="16" textAnchor="middle" fontSize="9" fill="currentColor">+10</text>
              <path d="M20 12a8 8 0 1 1-3-6.2" fill="none" stroke="currentColor" strokeWidth="1.5" />
            </CtrlButton>
            <CtrlButton big={kids} label={muted ? "Unmute" : "Mute"} onClick={() => video.current && (video.current.muted = !video.current.muted)}>
              <path d="M4 9v6h4l5 4V5L8 9H4z" fill="currentColor" />
              {muted || volume === 0 ? <path d="M16 9l5 6M21 9l-5 6" stroke="currentColor" strokeWidth="2" /> : <path d="M16 8a5 5 0 0 1 0 8" stroke="currentColor" strokeWidth="2" fill="none" />}
            </CtrlButton>
            <input
              type="range"
              aria-label="Volume"
              min={0}
              max={1}
              step={0.05}
              value={muted ? 0 : volume}
              onChange={(e) => {
                if (!video.current) return;
                video.current.volume = Number(e.target.value);
                video.current.muted = false;
              }}
              className="hidden h-11 w-24 accent-red-600 sm:block"
            />
            <span className="ml-1 text-sm tabular-nums text-zinc-300">
              {formatTime(time)} / {formatTime(duration)}
            </span>
            <span className="flex-1" />
            {pb.subtitles.length > 0 && (
              <div className="relative">
                <CtrlButton big={kids} label="Subtitles" onClick={() => setMenu(menu === "subs" ? "" : "subs")} active={captions !== "off"}>
                  <rect x="3" y="6" width="18" height="12" rx="2" fill="none" stroke="currentColor" strokeWidth="1.5" />
                  <text x="12" y="15" textAnchor="middle" fontSize="7" fontWeight="bold" fill="currentColor">CC</text>
                </CtrlButton>
                {menu === "subs" && (
                  <ul className="absolute right-0 bottom-12 w-56 overflow-hidden rounded-lg bg-zinc-900 text-sm ring-1 ring-zinc-700">
                    {[{ id: "off", label: "Off" }, ...pb.subtitles].map((s) => (
                      <li key={s.id}>
                        <button
                          type="button"
                          onClick={() => {
                            chooseCaptions(s.id);
                            setMenu("");
                          }}
                          className={`block min-h-11 w-full px-4 text-left hover:bg-zinc-800 ${captions === s.id ? "font-semibold text-white" : "text-zinc-300"}`}
                        >
                          {captions === s.id ? "✓ " : ""}
                          {s.label}
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
            {!kids && (
              <div className="relative">
                <button
                  type="button"
                  onClick={() => setMenu(menu === "speed" ? "" : "speed")}
                  aria-label="Playback speed"
                  title="Playback speed"
                  className={`flex h-11 min-w-11 items-center justify-center rounded-full px-2 text-sm font-semibold tabular-nums hover:bg-white/10 ${speed !== 1 ? "text-red-500" : "text-white"}`}
                >
                  {speed}x
                </button>
                {menu === "speed" && (
                  <ul className="absolute right-0 bottom-12 w-36 overflow-hidden rounded-lg bg-zinc-900 text-sm ring-1 ring-zinc-700">
                    {SPEEDS.map((r) => (
                      <li key={r}>
                        <button
                          type="button"
                          onClick={() => {
                            setSpeed(r);
                            setMenu("");
                          }}
                          className={`block min-h-11 w-full px-4 text-left hover:bg-zinc-800 ${speed === r ? "font-semibold text-white" : "text-zinc-300"}`}
                        >
                          {speed === r ? "✓ " : ""}
                          {r === 1 ? "Normal" : `${r}x`}
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
            {pipSupported && (
              <CtrlButton big={kids} label="Picture in picture" onClick={pip}>
                <rect x="3" y="5" width="18" height="14" rx="2" fill="none" stroke="currentColor" strokeWidth="1.5" />
                <rect x="12" y="11" width="7" height="6" rx="1" fill="currentColor" />
              </CtrlButton>
            )}
            {pb.next && (
              <CtrlButton big={kids} label={`Next: ${pb.next.label}`} onClick={() => navigate(`/watch/${pb.next!.file_id}`, { replace: true })}>
                <path d="M6 5.5v13l9-6.5zM17 5h2v14h-2z" fill="currentColor" />
              </CtrlButton>
            )}
            <CtrlButton big={kids} label="Full screen" onClick={fullscreen}>
              <path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" fill="none" stroke="currentColor" strokeWidth="2" />
            </CtrlButton>
          </div>
        </div>
      </div>
    </div>
  );
}

function CtrlButton({ label, onClick, children, active, big }: { label: string; onClick: () => void; children: React.ReactNode; active?: boolean; big?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      title={label}
      className={`flex items-center justify-center rounded-full hover:bg-white/10 ${big ? "size-14" : "size-11"} ${active ? "text-red-500" : "text-white"}`}
    >
      <svg viewBox="0 0 24 24" className={big ? "size-9" : "size-6"} aria-hidden="true">
        {children}
      </svg>
    </button>
  );
}
