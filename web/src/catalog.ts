import { get, post, request } from "./api";
import { keep, recall } from "./cache";

export interface Title {
  id: number;
  kind: "movie" | "show";
  name: string;
  year?: number;
  overview?: string;
  rating?: number;
  genres: string[];
  poster_url?: string;
  backdrop_url?: string;
  thumb_url?: string;
  episodes: number;
  seasons: number;
  added_at: string;
  /** "videos" for clip collections from Media\Videos. */
  section?: "library" | "videos";
  certification?: string;
  kids_override?: "" | "allow" | "deny";
  kids_allowed?: boolean;
}

export interface Progress {
  position_s: number;
  duration_s?: number;
  completed: boolean;
}

export interface MediaFile {
  id: number;
  rel_path: string;
  size: number;
  part?: number;
  extra?: boolean;
  duration_s?: number;
  video_codec?: string;
  width?: number;
  height?: number;
  progress?: Progress;
  thumb_url?: string;
}

export interface Episode {
  id: number;
  number: number;
  number_end: number;
  name?: string;
  overview?: string;
  air_date?: string;
  still_url?: string;
  files: MediaFile[];
}

export interface Season {
  number: number;
  episodes: Episode[];
}

export interface TitleDetail extends Omit<Title, "seasons"> {
  tagline?: string;
  runtime_min?: number;
  cast: { name: string; character?: string }[] | null;
  files: MediaFile[];
  seasons: Season[];
  watched: boolean;
  in_list?: boolean;
  play: { file_id: number; label: string; position_s: number; resume: boolean } | null;
}

export interface ContinueItem extends Title {
  file_thumb_url?: string;
  file_id: number;
  label: string;
  position_s: number;
  duration_s: number;
}

export interface HomeRow {
  id: string;
  title: string;
  titles?: Title[];
  items?: ContinueItem[];
}

export interface Home {
  hero: Title | null;
  rows: HomeRow[];
}

export interface Subtitle {
  id: string;
  label: string;
  language?: string;
  forced?: boolean;
  url: string;
}

export interface Playback {
  file: { id: number; title_id: number; kind: string; title_name: string; duration_s: number; backdrop_url?: string; thumb_url?: string; size: number };
  label: string;
  mode: "direct" | "remux" | "transcode";
  reason: string;
  url?: string;
  mime_type?: string;
  resume_s: number;
  subtitles: Subtitle[];
  next: { file_id: number; label: string } | null;
  can_download: boolean;
  picture_subtitles?: number;
  download_url?: string;
  mobile_download_url?: string;
  mobile_ready?: boolean;
  saver_url?: string;
  original_mb_per_hour?: number;
  saver_mb_per_hour?: number;
  at_home: boolean;
  saver_only?: boolean;
  time_left_s?: number;
}

export const fetchMyList = () => keep("mylist", get<{ titles: Title[] }>("/api/v1/mylist").then((r) => r.titles));
export const myListNow = () => recall<Title[]>("mylist");

export interface BrowseParams {
  kind?: string;
  genre?: string;
  q?: string;
  sort?: string;
  watched?: string;
  page?: number;
  limit?: number;
}

export const fetchHome = () => keep("home", get<Home>("/api/v1/home"));
/** The home page as it was last time, if this profile has opened it. */
export const homeNow = () => recall<Home>("home");
/** Genres of movies and shows, or with kind "video" the Videos categories. */
export const fetchGenres = (kind = "") => keep(`genres:${kind}`, get<{ genres: string[] }>(`/api/v1/genres${kind ? `?kind=${kind}` : ""}`).then((r) => r.genres));
export const genresNow = (kind = "") => recall<string[]>(`genres:${kind}`);
export const fetchTitle = (id: number) => keep(`title:${id}`, get<TitleDetail>(`/api/v1/titles/${id}`));
export const titleNow = (id: number) => recall<TitleDetail>(`title:${id}`);

export interface BrowseResult {
  titles: Title[];
  total: number;
  page: number;
  page_size: number;
}

function browseQuery(p: BrowseParams) {
  const q = new URLSearchParams();
  Object.entries(p).forEach(([k, v]) => {
    if (v !== undefined && v !== "") q.set(k, String(v));
  });
  return q.toString();
}

export function browse(p: BrowseParams) {
  const q = browseQuery(p);
  return keep(`browse:${q}`, get<BrowseResult>(`/api/v1/titles?${q}`));
}
export const browseNow = (p: BrowseParams) => recall<BrowseResult>(`browse:${browseQuery(p)}`);

export const fetchPlayback = (fileId: number, caps: string) =>
  get<Playback>(`/api/v1/media/${fileId}/playback?caps=${encodeURIComponent(caps)}`);

export const setInList = (titleId: number, inList: boolean) =>
  request<void>(inList ? "POST" : "DELETE", `/api/v1/titles/${titleId}/list`);

export const setKidsOverride = (titleId: number, kids: "" | "allow" | "deny") =>
  post<void>(`/api/v1/titles/${titleId}/kids`, { kids });

export const setWatched = (titleId: number, watched: boolean, fileId?: number) =>
  post<void>(`/api/v1/titles/${titleId}/watched`, { watched, file_id: fileId });

export function saveProgress(fileId: number, position_s: number, duration_s: number, keepalive = false) {
  if (keepalive) {
    // Survives the page closing (fetch keepalive can still send headers).
    return fetch(`/api/v1/progress/${fileId}`, {
      method: "PUT",
      keepalive: true,
      credentials: "same-origin",
      headers: { "X-Requested-With": "DriveFlix", "Content-Type": "application/json" },
      body: JSON.stringify({ position_s, duration_s }),
    }).then(() => undefined);
  }
  return request<{ completed: boolean; time_left_s?: number }>("PUT", `/api/v1/progress/${fileId}`, { position_s, duration_s });
}

/**
 * A video's name without the number its file starts with ("001 - Dovetails"
 * is shown as "Dovetails"); the list already numbers each row.
 */
export function tidyVideoName(name: string): string {
  const m = /^\s*#?\d{1,3}\s*[-–.)_:]\s*(\S.*)$/.exec(name);
  return m ? m[1] : name;
}

/** The best wide picture for a title: TMDB backdrop, else a frame grab. */
export function wideArt(t: { backdrop_url?: string; thumb_url?: string }): string | undefined {
  return t.backdrop_url ?? t.thumb_url;
}

/** A stable color for titles with no picture at all. */
export function placeholderHue(id: number): number {
  return (id * 47) % 360;
}

/** Removes a title from Continue Watching for this profile. */
export const clearProgress = (titleId: number) => request<void>("DELETE", `/api/v1/progress/title/${titleId}`);

/**
 * Quietly loads the tab pages in the background after the app opens, so
 * the first tap on Shows, Movies, Videos or My List is instant as well.
 */
export function warmPages() {
  const quiet = () => undefined;
  for (const kind of ["show", "movie", "video"]) {
    if (!browseNow(browseDefaults(kind))) void browse(browseDefaults(kind)).catch(quiet);
    if (!genresNow(kind)) void fetchGenres(kind).catch(quiet);
  }
  if (!myListNow()) void fetchMyList().catch(quiet);
}

/** What a tab asks for when first opened (no filters). */
export function browseDefaults(kind: string): BrowseParams {
  return { kind, genre: "", sort: "name", watched: "", limit: kind === "video" ? 200 : undefined, page: 1 };
}
