import { beforeEach, describe, expect, it, vi } from "vitest";
import { listPublicTags, listSuggestions } from "./admin";

describe("admin api", () => {
  beforeEach(() => {
    vi.stubGlobal("fetch", vi.fn());
  });

  it("listPublicTags uses the versioned public tags endpoint", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ tags: [{ id: "t1", slug: "tech", label: "Tech" }] }),
    });

    const tags = await listPublicTags({ appliesTo: "meme" });

    expect(tags).toHaveLength(1);
    const calledURL = new URL((globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0][0] as string);
    expect(calledURL.pathname).toBe("/api/v1/tags");
    expect(calledURL.search).toBe("?appliesTo=meme");
  });

  it("listSuggestions returns mixed meme and situation suggestions", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: true,
      json: () =>
        Promise.resolve({
          suggestions: [
            {
              id: "m1",
              kind: "meme",
              title: "Meme",
              imageUrl: "https://example.com/a.jpg",
              text: null,
              tagIds: [],
              status: "pending",
            },
            {
              id: "s1",
              kind: "situation",
              title: null,
              imageUrl: null,
              text: "Situation",
              tagIds: [],
              status: "pending",
            },
          ],
        }),
    });

    const { suggestions } = await listSuggestions({ status: "pending" });

    expect(suggestions).toHaveLength(2);
    expect(suggestions[1].kind).toBe("situation");
    const calledURL = new URL((globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls[0][0] as string);
    expect(calledURL.pathname).toBe("/api/v1/admin/suggestions");
    expect(calledURL.search).toBe("?status=pending");
  });

  it("listSuggestions throws on backend errors", async () => {
    (globalThis.fetch as ReturnType<typeof vi.fn>).mockResolvedValueOnce({
      ok: false,
      json: () => Promise.resolve({ error: "failed to list suggestions" }),
    });

    await expect(listSuggestions({ status: "pending" })).rejects.toThrow("failed to list suggestions");
  });
});
