import { describe, expect, it } from "vitest";
import type { Home, Title } from "./catalog";
import { pickHeroes } from "./pages/HomePage";

const t = (id: number, art = true): Title =>
  ({ id, kind: "movie", name: `T${id}`, genres: [], episodes: 0, seasons: 0, added_at: "", backdrop_url: art ? `/b/${id}` : undefined }) as Title;

describe("banner line up", () => {
  it("starts with the server's pick, mixes rows, skips titles without a picture and repeats", () => {
    const home: Home = {
      hero: t(1),
      rows: [
        { id: "continue", title: "Continue", items: [] },
        { id: "shows", title: "Shows", titles: [t(2), t(3, false), t(4)] },
        { id: "movies", title: "Movies", titles: [t(1), t(5), t(6), t(7)] },
      ],
    };
    expect(pickHeroes(home).map((x) => x.id)).toEqual([1, 2, 5, 4, 6]);
  });
  it("falls back to the first title when nothing has a picture", () => {
    expect(pickHeroes({ hero: null, rows: [{ id: "m", title: "M", titles: [t(9, false)] }] }).map((x) => x.id)).toEqual([9]);
    expect(pickHeroes({ hero: null, rows: [] })).toEqual([]);
  });
});
