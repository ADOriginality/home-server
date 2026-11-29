import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, errorMessage } from "../api";
import { PlayIcon } from "../Cards";
import { fetchPlayback, saveProgress, type Playback } from "../catalog";
import { attachStream } from "../hls";
import {
  clampSeek,
  detectCaps,
  formatTime,
  keyAction,
  loadPrefs,
  netInfo,
  onEndedAction,
  pickSource,
  pickSubtitle,
  savePrefs,
  shouldSave,
  showNextCard,
  SLEEP_CHOICES,
  SPEEDS,
  tapZone,
  type Quality,
} from "../player";
import { navigate } from "../router";
import { useUser } from "../userContext";

function browserCaps(): string {
  const v = document.createElement("video");
  return detectCaps((t) => v.canPlayType(t), v.canPlayType("application/vnd.apple.mpegurl") !== "", "MediaSource" in window);
}

type FsVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void };
type Menu = "" | "subs" | "speed" | "settings";

// Full screen for the page itself. iPhones only offer it for their own video
// player, which would take over from this one, so there it is never used.
const canFullscreen = typeof document !== "undefined" && typeof document.documentElement.requestFullscreen === "function";
const pipSupported = typeof document !== "undefined" && "pictureInPictureEnabled" in document && document.pictureInPictureEnabled;

/**
 * The player. It is one long lived screen: going to the next episode swaps
 * the video inside it, so full screen and picture in picture carry on.
 */
export default function PlayerPage({ fileId }: { fileId: number }) {
  const [pb, setPb] = useState<Playback | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Shown for a few seconds after resuming.
  const [startOver, setStartOver] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [captions, setCaptions] = useState<string>("off");
  const [menu, setMenu] = useState<Menu>("");
  const [quality, setQuality] = useState<Quality>(() => loadPrefs().quality);
  const [autoplay, setAutoplay] = useState(() => loadPrefs().autoplay);
  const [speed, setSpeed] = useState(1);
  const [controls, setControls] = useState(true);
  const [buffering, setBuffering] = useState(false);
  // "ask": Still watching?  "sleep": the sleep timer ran out.
  // "timeup": a kids profile used today's screen time.
  const [stopped, setStopped] = useState<"" | "ask" | "sleep" | "timeup" | "ended">("");
  const [sleep, setSleep] = useState("off");
  const [timeLeft, setTimeLeft] = useState<number | null>(null);
  const [flash, setFlash] = useState<"" | "back" | "forward">("");
  const [hover, setHover] = useState<{ x: number; t: number } | null>(null);
  // How far the video has loaded ahead, for the lighter part of the bar.
  const [buffered, setBuffered] = useState(0);
  const kids = !!useUser()?.kids;

  const video = useRef<FsVideo>(null);
  const box = useRef<HTMLDivElement>(null);
  const lastSaved = useRef<number | null>(null);
  // Where to jump once the browser knows the video's length. Setting
  // currentTime earlier is ignored by iPhones and some Android browsers.
  const pendingSeek = useRef(0);
  // Last known position, kept outside the video element so leaving the
  // page can still save it after React has removed the element.
  const pos = useRef({ t: 0, d: 0 });
  const hideTimer = useRef<number | undefined>(undefined);
  const menuRef = useRef<Menu>("");
  menuRef.current = menu;
  const rate = useRef(1);
  // Episodes played in a row without anyone touching the player.
  const autoCount = useRef(0);
  const sleepAt = useRef(0);
  const lastTap = useRef({ t: 0, x: 0 });
  const tapTimer = useRef<number | undefined>(undefined);

  // Load the video's details whenever the file changes.
  // Black behind the player, so no strip of the page shows under it on
  // phones whose bars change size.
  useEffect(() => {
    document.documentElement.classList.add("player-open");
    return () => document.documentElement.classList.remove("player-open");
  }, []);
  useEffect(() => {
    let live = true;
    // The previous video stays on screen until the next one is ready, so
    // full screen and picture in picture carry over between episodes.
    setError(null);
    setStopped("");
    setTime(0);
    setDuration(0);
    setMenu("");
    setBuffering(false);
    lastSaved.current = null;
    pendingSeek.current = 0;
    pos.current = { t: 0, d: 0 };
    fetchPlayback(fileId, browserCaps()).then(
      (p) => {
        if (!live) return;
        setPb(p);
        pendingSeek.current = p.resume_s > 0 ? p.resume_s : 0;
        pos.current = { t: p.resume_s, d: p.file.duration_s };
        setStartOver(p.resume_s > 0);
        setCaptions(pickSubtitle(p.subtitles, loadPrefs().subtitles));
        setTimeLeft(p.time_left_s ?? null);
      },
      (e) => {
        if (!live) return;
        if (e instanceof ApiError && e.code === "time_up") setStopped("timeup");
        else setError(errorMessage(e));
      },
    );
    return () => {
      live = false;
    };
  }, [fileId]);

  const source = pb ? pickSource(pb, quality, netInfo()) : { url: undefined, saver: false };

  // Attach the stream (direct file, or HLS for converted playback).
  useEffect(() => {
    const v = video.current;
    if (!v || !pb || !source.url) return;
    return attachStream(v, source.url, pb.mode !== "direct", (msg) => setError(msg));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pb, source.url]);

  const save = useCallback(
    (keepalive = false) => {
      const v = video.current;
      if (v && v.currentTime > 0 && pendingSeek.current === 0) {
        pos.current = { t: v.currentTime, d: Number.isFinite(v.duration) && v.duration > 0 ? v.duration : pos.current.d };
      }
      const { t, d } = pos.current;
      // Nothing played yet, or the resume jump has not happened: keep the
      // saved spot instead of overwriting it with 0. While the next video
      // is loading, the old one's position is not ours to save.
      if (!pb || pb.file.id !== fileId || !(t > 0) || t === lastSaved.current) return;
      lastSaved.current = t;
      void saveProgress(pb.file.id, t, d || pb.file.duration_s, keepalive).then(
        (r) => {
          if (!r || r.time_left_s === undefined) return;
          setTimeLeft(r.time_left_s);
          if (r.time_left_s <= 0) {
            video.current?.pause();
            setStopped("timeup");
          }
        },
        () => undefined,
      );
    },
    [pb, fileId],
  );

  // Jump to the resume point as soon as the browser can seek.
  const applySeek = useCallback(() => {
    const v = video.current;
    if (!v || pendingSeek.current <= 0 || v.readyState < 1) return;
    const target = clampSeek(pendingSeek.current, v.duration);
    if (target <= 0 || Math.abs(v.currentTime - target) <= 2) pendingSeek.current = 0;
    else v.currentTime = target;
  }, []);

  useEffect(() => {
    if (!startOver) return;
    const id = window.setTimeout(() => setStartOver(false), 10000);
    return () => window.clearTimeout(id);
  }, [startOver]);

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

  const chooseSpeed = (r: number) => {
    rate.current = r;
    setSpeed(r);
    if (video.current) video.current.playbackRate = r;
    setMenu("");
  };

  const chooseCaptions = useCallback(
    (id: string) => {
      setCaptions(id);
      const s = pb?.subtitles.find((x) => x.id === id);
      savePrefs({ subtitles: id === "off" || !s ? "off" : (s.language ?? "") });
    },
    [pb],
  );

  // Switching quality keeps the spot and keeps playing.
  const chooseQuality = (q: Quality) => {
    const v = video.current;
    // Only a real change of file needs the jump back to this spot.
    if (pb && v && v.currentTime > 1 && pickSource(pb, q, netInfo()).url !== source.url) pendingSeek.current = v.currentTime;
    setQuality(q);
    savePrefs({ quality: q });
    setMenu("");
  };

  const chooseSleep = (id: string) => {
    setSleep(id);
    const c = SLEEP_CHOICES.find((x) => x.id === id);
    sleepAt.current = c?.minutes ? Date.now() + c.minutes * 60000 : 0;
    setMenu("");
  };

  const pip = useCallback(() => {
    const v = video.current;
    if (!v) return;
    if (document.pictureInPictureElement) void document.exitPictureInPicture().catch(() => undefined);
    else void v.requestPictureInPicture?.().catch(() => undefined);
  }, []);

  const showControls = useCallback(() => {
    setControls(true);
    window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      // Keep the controls while a menu is open or the video is paused.
      if (video.current && !video.current.paused && menuRef.current === "") setControls(false);
    }, 3000);
  }, []);
  // Any touch, click or key counts as "someone is here".
  const poke = useCallback(() => {
    autoCount.current = 0;
    showControls();
  }, [showControls]);
  useEffect(() => () => window.clearTimeout(hideTimer.current), []);

  const toggle = useCallback(() => {
    const v = video.current;
    if (!v) return;
    if (v.paused) void v.play().catch(() => undefined);
    else v.pause();
  }, []);

  const seekBy = useCallback((d: number) => {
    const v = video.current;
    if (!v) return;
    pendingSeek.current = 0;
    v.currentTime = Math.max(0, Math.min((v.duration || 0) - 1, v.currentTime + d));
  }, []);

  const fullscreen = useCallback(() => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else if (box.current?.requestFullscreen) void box.current.requestFullscreen().catch(() => undefined);
    // iPhone has no full screen for pages, only for its own video player,
    // which would replace these controls. There the player already fills
    // the screen and turning the phone sideways gives the wide picture.
  }, []);

  const goNext = useCallback(() => {
    if (!pb?.next) return;
    save();
    navigate(`/watch/${pb.next.file_id}`, { replace: true });
  }, [pb, save]);

  const back = useCallback(() => {
    save();
    // Replace, so the browser's Back button does not bounce into the player.
    if (pb?.file.title_id) navigate(`/title/${pb.file.title_id}`, { replace: true });
    else history.back();
  }, [pb, save]);

  // Mouse: click plays or pauses. Touch: one tap shows or hides the
  // controls, a double tap on the left or right skips 10 seconds.
  const onSurface = (e: React.PointerEvent<HTMLVideoElement>) => {
    if (e.pointerType === "mouse") {
      poke();
      toggle();
      return;
    }
    const now = Date.now();
    const rect = e.currentTarget.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const zone = tapZone(x, rect.width);
    if (now - lastTap.current.t < 320 && zone !== "middle" && tapZone(lastTap.current.x, rect.width) === zone) {
      window.clearTimeout(tapTimer.current);
      lastTap.current = { t: 0, x: 0 };
      seekBy(zone === "back" ? -10 : 10);
      setFlash(zone);
      window.setTimeout(() => setFlash(""), 500);
      poke();
      return;
    }
    lastTap.current = { t: now, x };
    const wasShown = controls;
    window.clearTimeout(tapTimer.current);
    tapTimer.current = window.setTimeout(() => {
      if (wasShown && playing) {
        setControls(false);
        setMenu("");
      } else poke();
    }, 330);
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el instanceof HTMLInputElement && el.type !== "range") return;
      if (e.key === "Escape" && menuRef.current !== "") {
        setMenu("");
        return;
      }
      // Space and Enter on a focused button press that button.
      if ((e.key === " " || e.key === "Enter") && el instanceof HTMLButtonElement) return;
      const v = video.current;
      const a = keyAction(e.key, e);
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
          chooseCaptions(captions !== "off" ? "off" : ((pb?.subtitles.find((s) => !s.forced) ?? pb?.subtitles[0])?.id ?? "off"));
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [toggle, fullscreen, poke, pb, captions, chooseCaptions, seekBy]);

  // Lock screen and headphone controls (phones, tablets, media keys).
  useEffect(() => {
    if (!pb || !("mediaSession" in navigator)) return;
    const ms = navigator.mediaSession;
    const art = pb.file.backdrop_url ?? pb.file.thumb_url;
    try {
      ms.metadata = new MediaMetadata({
        title: pb.label,
        artist: "DriveFlix",
        artwork: art ? [{ src: art, sizes: "640x360", type: "image/jpeg" }] : [],
      });
      const set = (name: MediaSessionAction, fn: MediaSessionActionHandler | null) => {
        try {
          ms.setActionHandler(name, fn);
        } catch {
          // This browser does not offer that button.
        }
      };
      set("play", () => void video.current?.play().catch(() => undefined));
      set("pause", () => video.current?.pause());
      set("seekbackward", () => seekBy(-10));
      set("seekforward", () => seekBy(10));
      set("nexttrack", pb.next ? goNext : null);
      return () => {
        for (const n of ["play", "pause", "seekbackward", "seekforward", "nexttrack"] as MediaSessionAction[]) set(n, null);
      };
    } catch {
      return;
    }
  }, [pb, seekBy, goNext]);

  // Sleep timer.
  useEffect(() => {
    if (sleep === "off" || sleep === "end") return;
    const id = window.setInterval(() => {
      if (sleepAt.current && Date.now() >= sleepAt.current) {
        sleepAt.current = 0;
        setSleep("off");
        video.current?.pause();
        setStopped("sleep");
      }
    }, 5000);
    return () => window.clearInterval(id);
  }, [sleep]);

  const onEnded = () => {
    save();
    switch (onEndedAction({ hasNext: !!pb?.next, autoplay, autoCount: autoCount.current, sleepAtEnd: sleep === "end" })) {
      case "next":
        autoCount.current++;
        goNext();
        break;
      case "ask":
        setStopped("ask");
        break;
      default:
        if (sleep === "end") {
          setSleep("off");
          setStopped("sleep");
        } else setStopped("ended");
    }
  };

  const resume = () => {
    setStopped("");
    autoCount.current = 0;
    void video.current?.play().catch(() => undefined);
  };

  const fullScreenMessage = (title: string, body: React.ReactNode, extra?: React.ReactNode) => (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-black p-8 text-center text-zinc-200">
      <h1 className="text-2xl font-semibold">{title}</h1>
      <div className="max-w-md text-zinc-400">{body}</div>
      <div className="flex flex-wrap justify-center gap-3">
        {extra}
        <button type="button" onClick={() => (pb ? back() : history.back())} className="glass-pill press min-h-11 px-6 font-semibold">
          Go back
        </button>
      </div>
    </div>
  );

  if (stopped === "timeup") {
    return fullScreenMessage(
      "That is all for today",
      "Today's screen time is used up. There will be more tomorrow, or a grown up can add time from Manage profiles.",
    );
  }
  if (error) return fullScreenMessage("This video could not play", error);
  if (!pb) return <div className="min-h-dvh bg-black" />;
  if (!source.url) {
    return fullScreenMessage(
      pb.label,
      <>
        Browsers cannot play this file as it is ({pb.reason}). Convert it to MP4 with HandBrake (H.264 video, AAC audio), put the MP4 in the same
        folder, and it will play here.
      </>,
    );
  }

  const nextCard = stopped === "" && showNextCard(time, duration, !!pb.next) && autoplay && sleep !== "end";
  const hasQuality = !!pb.saver_url && !!pb.url && pb.saver_url !== pb.url;
  const shown = controls || !playing;
  // On a phone the menus are a sheet across the screen just above the
  // controls (wherever their button sits); on bigger screens they hang
  // off their button.
  const menuBox =
    "glass-strong glass-menu pop-in fixed inset-x-3 bottom-[calc(7.25rem+env(safe-area-inset-bottom))] z-40 max-h-[55vh] overflow-y-auto rounded-2xl text-sm sm:absolute sm:inset-x-auto sm:right-0 sm:bottom-14 sm:max-h-[60vh]";
  const item = (active: boolean) => `block min-h-11 w-full px-4 py-2 text-left hover:bg-white/10 ${active ? "font-semibold text-white" : "text-zinc-300"}`;

  return (
    <div ref={box} className={`fixed inset-0 z-50 bg-black select-none ${shown ? "" : "cursor-none"}`} onMouseMove={poke} onKeyDownCapture={poke}>
      <video
        ref={video}
        className="size-full"
        poster={pb.file.thumb_url ?? pb.file.backdrop_url}
        playsInline
        autoPlay
        preload="metadata"
        onPointerUp={onSurface}
        onDoubleClick={(e) => e.nativeEvent instanceof MouseEvent && !("ontouchstart" in window) && fullscreen()}
        onPlay={() => {
          setPlaying(true);
          setStopped("");
          showControls();
        }}
        onPause={() => {
          setPlaying(false);
          setControls(true);
          save();
        }}
        onWaiting={() => setBuffering(true)}
        onPlaying={() => {
          setBuffering(false);
          applySeek();
        }}
        onCanPlay={() => setBuffering(false)}
        onLoadedMetadata={(e) => {
          setDuration(e.currentTarget.duration || pb.file.duration_s);
          // A new file resets the speed: put the chosen one back.
          e.currentTarget.playbackRate = rate.current;
          applySeek();
        }}
        onSeeked={applySeek}
        onDurationChange={(e) => Number.isFinite(e.currentTarget.duration) && setDuration(e.currentTarget.duration)}
        onTimeUpdate={(e) => {
          const t = e.currentTarget.currentTime;
          setTime(t);
          if (pendingSeek.current > 0 || pb.file.id !== fileId) return;
          const d = e.currentTarget.duration;
          pos.current = { t, d: Number.isFinite(d) && d > 0 ? d : pos.current.d };
          if (shouldSave(lastSaved.current, t)) save();
        }}
        onVolumeChange={(e) => {
          setVolume(e.currentTarget.volume);
          setMuted(e.currentTarget.muted);
          savePrefs({ volume: e.currentTarget.volume, muted: e.currentTarget.muted });
        }}
        onRateChange={(e) => setSpeed(e.currentTarget.playbackRate)}
        onProgress={(e) => {
          const v = e.currentTarget;
          let end = 0;
          for (let i = 0; i < v.buffered.length; i++) {
            if (v.buffered.start(i) <= v.currentTime + 1 && v.buffered.end(i) > end) end = v.buffered.end(i);
          }
          setBuffered(end);
        }}
        onEnded={onEnded}
      >
        {pb.subtitles.map((s) => (
          <track key={s.id} id={s.id} kind="subtitles" src={s.url} label={s.label} srcLang={s.language || undefined} />
        ))}
      </video>

      {flash && (
        <div className={`pointer-events-none absolute top-1/2 -translate-y-1/2 ${flash === "back" ? "left-[12%]" : "right-[12%]"}`}>
          <span className="glass-pill pop-in flex size-20 items-center justify-center text-lg font-bold">{flash === "back" ? "-10" : "+10"}</span>
        </div>
      )}

      {buffering && stopped === "" && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <div className="size-14 rounded-full border-4 border-white/20 border-t-white motion-safe:animate-spin" />
        </div>
      )}

      {startOver && pb.resume_s > 0 && stopped === "" && (
        <button
          type="button"
          onClick={() => {
            pendingSeek.current = 0;
            setStartOver(false);
            if (video.current) {
              video.current.currentTime = 0;
              void video.current.play().catch(() => undefined);
            }
          }}
          className="glass-pill press absolute top-24 left-1/2 z-30 -translate-x-1/2 px-5 py-2.5 text-sm font-semibold whitespace-nowrap hover:bg-white/20"
        >
          Resumed from {formatTime(pb.resume_s)}. Start over
        </button>
      )}

      {timeLeft !== null && timeLeft > 0 && timeLeft <= 300 && stopped === "" && (
        <div className="glass-pill pointer-events-none absolute top-24 right-4 z-30 px-4 py-2 text-sm font-semibold">
          {Math.max(1, Math.ceil(timeLeft / 60))} min of screen time left
        </div>
      )}

      {!playing && !buffering && stopped === "" && menu === "" && (
        <button
          type="button"
          aria-label="Play"
          onClick={toggle}
          className="glass-pill press absolute top-1/2 left-1/2 z-30 flex size-20 -translate-x-1/2 -translate-y-1/2 items-center justify-center hover:bg-white/20 sm:size-24"
        >
          <PlayIcon className="ml-1 size-10 text-white" />
        </button>
      )}

      {/* Phones: skip back and forward sit either side of the middle while
          the controls are showing (a double tap on either side works too). */}
      {shown && stopped === "" && menu === "" && (
        <div className="pointer-events-none absolute inset-x-0 top-1/2 z-30 flex -translate-y-1/2 justify-between px-[9%] sm:hidden">
          {([-10, 10] as const).map((d) => (
            <button
              key={d}
              type="button"
              aria-label={d < 0 ? "Back 10 seconds" : "Forward 10 seconds"}
              onClick={() => {
                seekBy(d);
                poke();
              }}
              className="glass-pill press pointer-events-auto flex size-14 items-center justify-center"
            >
              <svg viewBox="0 0 24 24" className="size-8" aria-hidden="true">
                <text x="12" y="16" textAnchor="middle" fontSize="8" fontWeight="bold" fill="currentColor">10</text>
                <path d={d < 0 ? "M4 12a8 8 0 1 0 3-6.2M7 2.5v3.6h3.6" : "M20 12a8 8 0 1 1-3-6.2M17 2.5v3.6h-3.6"} fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </button>
          ))}
        </div>
      )}

      {(stopped === "ask" || stopped === "sleep" || stopped === "ended") && (
        <div className="absolute inset-0 z-40 flex items-center justify-center bg-black/75 p-6 backdrop-blur-sm">
          <div className="glass-strong glass-menu pop-in w-full max-w-sm rounded-3xl p-6 text-center" style={{ transformOrigin: "center" }}>
            <h2 className="text-xl font-semibold">{stopped === "ask" ? "Still watching?" : stopped === "sleep" ? "Sleep timer ended" : "Finished"}</h2>
            <p className="mt-2 text-sm text-zinc-400">
              {stopped === "ask"
                ? "Playback paused to save data, since nobody has touched the player for a while."
                : stopped === "sleep"
                  ? "Playback stopped. Sweet dreams."
                  : pb.label}
            </p>
            <div className="mt-5 flex flex-col gap-2">
              {pb.next && stopped !== "sleep" && (
                <button
                  type="button"
                  autoFocus
                  onClick={() => {
                    autoCount.current = 0;
                    goNext();
                  }}
                  className="press min-h-12 rounded-full bg-white px-5 font-bold text-black"
                >
                  Play {pb.next.label}
                </button>
              )}
              {stopped === "sleep" && time < duration - 1 && (
                <button type="button" autoFocus onClick={resume} className="press min-h-12 rounded-full bg-white px-5 font-bold text-black">
                  Keep watching
                </button>
              )}
              <button type="button" onClick={back} className="glass-pill press min-h-12 px-5 font-semibold">
                Back to {pb.file.title_name || "the title"}
              </button>
            </div>
          </div>
        </div>
      )}

      {nextCard && pb.next && (
        <button
          type="button"
          onClick={() => {
            autoCount.current = 0;
            goNext();
          }}
          className="glass-strong pop-in press absolute right-4 bottom-32 z-30 max-w-[80vw] rounded-2xl px-5 py-3 text-left hover:bg-white/10 sm:right-8"
        >
          <span className="block text-xs text-zinc-400">Up next in {Math.max(0, Math.ceil(duration - time))}s</span>
          <span className="block truncate font-semibold">{pb.next.label}</span>
        </button>
      )}

      {/* The controls: only the two bars take clicks, so the picture between them still does. */}
      <div className={`pointer-events-none absolute inset-0 z-20 flex flex-col justify-between motion-safe:transition-opacity ${shown ? "opacity-100" : "opacity-0"}`}>
        <div
          className={`flex items-center gap-3 bg-gradient-to-b from-black/80 to-transparent p-3 pt-[max(0.75rem,env(safe-area-inset-top))] sm:p-5 ${shown ? "pointer-events-auto" : ""}`}
        >
          <button type="button" onClick={back} aria-label="Back" className="glass-pill press flex size-11 shrink-0 items-center justify-center">
            <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
              <path d="M15 18l-6-6 6-6" />
            </svg>
          </button>
          <h1 className="truncate font-semibold">{pb.label}</h1>
          {source.saver && (
            <span className="shrink-0 rounded-full bg-white/15 px-2.5 py-0.5 text-xs font-semibold text-zinc-200" title="Playing the smaller 480p copy">
              Data saver
            </span>
          )}
          {sleep !== "off" && <span className="shrink-0 rounded-full bg-white/15 px-2.5 py-0.5 text-xs font-semibold text-zinc-200">Sleep timer on</span>}
        </div>

        <div
          className={`bg-gradient-to-t from-black/90 to-transparent p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:p-5 ${shown ? "pointer-events-auto" : ""}`}
        >
          <div
            className="relative"
            onPointerMove={(e) => {
              const r = e.currentTarget.getBoundingClientRect();
              const f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
              setHover({ x: f * 100, t: f * (duration || 0) });
            }}
            onPointerLeave={() => setHover(null)}
          >
            {hover && duration > 0 && (
              <span
                className="glass-strong glass-menu pointer-events-none absolute -top-8 -translate-x-1/2 rounded-full px-2.5 py-1 text-xs font-semibold tabular-nums"
                style={{ left: `clamp(1.5rem, ${hover.x}%, calc(100% - 1.5rem))` }}
              >
                {formatTime(hover.t)}
              </span>
            )}
            <input
              type="range"
              aria-label="Seek"
              aria-valuetext={`${formatTime(time)} of ${formatTime(duration)}`}
              min={0}
              max={duration || 0}
              step={1}
              value={Math.min(time, duration || 0)}
              onChange={(e) => {
                pendingSeek.current = 0;
                if (video.current) video.current.currentTime = Number(e.target.value);
                poke();
              }}
              className="scrub h-11 w-full cursor-pointer"
              style={{
                ["--played" as string]: `${duration ? (Math.min(time, duration) / duration) * 100 : 0}%`,
                ["--buffered" as string]: `${duration ? Math.min(100, (buffered / duration) * 100) : 0}%`,
              }}
            />
          </div>
          <div className="flex items-center gap-1 sm:flex-wrap sm:gap-2">
            <CtrlButton big={kids} label={playing ? "Pause" : "Play"} onClick={toggle}>
              {playing ? (
                <path d="M7 5h3v14H7zM14 5h3v14h-3z" fill="currentColor" />
              ) : (
                <path d="M8 5.14v13.72a1 1 0 0 0 1.5.86l11.04-6.86a1 1 0 0 0 0-1.72L9.5 4.28A1 1 0 0 0 8 5.14z" fill="currentColor" />
              )}
            </CtrlButton>
            {/* Phones keep one tidy row: skipping moves next to the big
                play button, and the phone's own buttons set the volume. */}
            <span className="hidden sm:contents">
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
            </span>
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
              className="scrub hidden h-11 w-24 sm:block"
              style={{ ["--played" as string]: `${(muted ? 0 : volume) * 100}%`, ["--buffered" as string]: "0%" }}
            />
            <span className="ml-1 text-sm whitespace-nowrap tabular-nums text-zinc-300">
              {formatTime(time)} / {formatTime(duration)}
            </span>
            <span className="flex-1" />
            {pb.subtitles.length > 0 && (
              <div className="relative">
                <CtrlButton big={kids} label="Subtitles" onClick={() => setMenu(menu === "subs" ? "" : "subs")} active={captions !== "off"} expanded={menu === "subs"}>
                  <rect x="3" y="6" width="18" height="12" rx="2" fill="none" stroke="currentColor" strokeWidth="1.5" />
                  <text x="12" y="15" textAnchor="middle" fontSize="7" fontWeight="bold" fill="currentColor">CC</text>
                </CtrlButton>
                {menu === "subs" && (
                  <ul className={`${menuBox} sm:w-56`}>
                    {[{ id: "off", label: "Off" }, ...pb.subtitles].map((s) => (
                      <li key={s.id}>
                        <button
                          type="button"
                          onClick={() => {
                            chooseCaptions(s.id);
                            setMenu("");
                          }}
                          className={item(captions === s.id)}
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
            <div className="relative">
              <CtrlButton big={kids} label="Settings" onClick={() => setMenu(menu === "settings" ? "" : "settings")} active={source.saver || sleep !== "off"} expanded={menu === "settings"}>
                <path
                  d="M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zm7.4-2.5a7.5 7.5 0 0 0 0-2l2.1-1.6-2-3.5-2.5 1a7.6 7.6 0 0 0-1.7-1L15 3h-4l-.3 2.9a7.6 7.6 0 0 0-1.7 1l-2.5-1-2 3.5L6.6 11a7.5 7.5 0 0 0 0 2l-2.1 1.6 2 3.5 2.5-1a7.6 7.6 0 0 0 1.7 1L11 21h4l.3-2.9a7.6 7.6 0 0 0 1.7-1l2.5 1 2-3.5z"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.5"
                />
              </CtrlButton>
              {menu === "settings" && (
                <div className={`${menuBox} sm:w-72`}>
                  {hasQuality && !kids && (
                    <>
                      <p className="px-4 pt-3 pb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">Quality</p>
                      {(
                        [
                          ["auto", "Auto", pb.at_home ? "Full quality at home, data saver away" : "Data saver while away from home"],
                          ["original", "Full quality", pb.original_mb_per_hour ? `About ${mbh(pb.original_mb_per_hour)} an hour` : ""],
                          ["saver", "Data saver", pb.saver_mb_per_hour ? `480p, about ${mbh(pb.saver_mb_per_hour)} an hour` : "480p"],
                        ] as [Quality, string, string][]
                      ).map(([q, label, hint]) => (
                        <button key={q} type="button" onClick={() => chooseQuality(q)} className={item(quality === q)}>
                          {quality === q ? "✓ " : ""}
                          {label}
                          {hint && <span className="block text-xs font-normal text-zinc-500">{hint}</span>}
                        </button>
                      ))}
                    </>
                  )}
                  {pb.saver_only && <p className="px-4 pt-3 text-xs text-zinc-500">Away from home this plays in data saver quality.</p>}
                  {!kids && (
                    <div className="sm:hidden">
                      <p className="px-4 pt-3 pb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">Speed</p>
                      <div className="flex gap-1.5 overflow-x-auto px-3 pb-1">
                        {SPEEDS.map((r) => (
                          <button
                            key={r}
                            type="button"
                            onClick={() => chooseSpeed(r)}
                            aria-pressed={speed === r}
                            className={`min-h-11 min-w-14 flex-none rounded-full px-3 text-sm font-semibold tabular-nums ${speed === r ? "bg-white text-black" : "bg-white/10 text-zinc-200"}`}
                          >
                            {r === 1 ? "1x" : `${r}x`}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}
                  <p className="px-4 pt-3 pb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">Sleep timer</p>
                  {SLEEP_CHOICES.map((c) => (
                    <button key={c.id} type="button" onClick={() => chooseSleep(c.id)} className={item(sleep === c.id)}>
                      {sleep === c.id ? "✓ " : ""}
                      {c.label}
                    </button>
                  ))}
                  {pb.next && (
                    <>
                      <p className="px-4 pt-3 pb-1 text-xs font-semibold tracking-wide text-zinc-500 uppercase">When this ends</p>
                      <button
                        type="button"
                        onClick={() => {
                          setAutoplay(!autoplay);
                          savePrefs({ autoplay: !autoplay });
                        }}
                        aria-pressed={autoplay}
                        className={item(false)}
                      >
                        {autoplay ? "✓ " : ""}Play the next one automatically
                      </button>
                    </>
                  )}
                  {!canFullscreen && <p className="px-4 pt-2 pb-3 text-xs text-zinc-500">For a bigger picture, turn the phone sideways.</p>}
                </div>
              )}
            </div>
            {!kids && (
              <div className="relative hidden sm:block">
                <button
                  type="button"
                  onClick={() => setMenu(menu === "speed" ? "" : "speed")}
                  aria-label="Playback speed"
                  aria-expanded={menu === "speed"}
                  title="Playback speed"
                  className={`flex h-11 min-w-11 items-center justify-center rounded-full px-2 text-sm font-semibold tabular-nums hover:bg-white/10 ${speed !== 1 ? "text-red-500" : "text-white"}`}
                >
                  {speed}x
                </button>
                {menu === "speed" && (
                  <ul className={`${menuBox} sm:w-36`}>
                    {SPEEDS.map((r) => (
                      <li key={r}>
                        <button type="button" onClick={() => chooseSpeed(r)} className={item(speed === r)}>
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
              <span className="hidden sm:contents">
                <CtrlButton big={kids} label="Picture in picture" onClick={pip}>
                  <rect x="3" y="5" width="18" height="14" rx="2" fill="none" stroke="currentColor" strokeWidth="1.5" />
                  <rect x="12" y="11" width="7" height="6" rx="1" fill="currentColor" />
                </CtrlButton>
              </span>
            )}
            {pb.next && (
              <CtrlButton big={kids} label={`Next: ${pb.next.label}`} onClick={goNext}>
                <path d="M6 5.5v13l9-6.5zM17 5h2v14h-2z" fill="currentColor" />
              </CtrlButton>
            )}
            {canFullscreen && (
              <CtrlButton big={kids} label="Full screen" onClick={fullscreen}>
                <path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" fill="none" stroke="currentColor" strokeWidth="2" />
              </CtrlButton>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

function CtrlButton({
  label,
  onClick,
  children,
  active,
  big,
  expanded,
}: {
  label: string;
  onClick: () => void;
  children: React.ReactNode;
  active?: boolean;
  big?: boolean;
  expanded?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      aria-expanded={expanded}
      title={label}
      className={`flex items-center justify-center rounded-full hover:bg-white/10 ${big ? "size-14" : "size-11"} ${active ? "text-red-500" : "text-white"}`}
    >
      <svg viewBox="0 0 24 24" className={big ? "size-9" : "size-6"} aria-hidden="true">
        {children}
      </svg>
    </button>
  );
}

function mbh(mb: number): string {
  return mb >= 1000 ? `${(mb / 1000).toFixed(1)} GB` : `${Math.round(mb / 10) * 10 || mb} MB`;
}
