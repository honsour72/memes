import { describe, expect, it } from "vitest";
import { getApiBaseUrl } from "./client";
import { resolveMediaURL } from "./media";

describe("resolveMediaURL", () => {
  it("resolves backend static paths against the API origin", () => {
    expect(resolveMediaURL("/static/uploads/memes/card.webp")).toBe(
      new URL("/static/uploads/memes/card.webp", getApiBaseUrl()).toString(),
    );
  });

  it("keeps absolute and data URLs unchanged", () => {
    expect(resolveMediaURL("https://cdn.example/meme.png")).toBe("https://cdn.example/meme.png");
    expect(resolveMediaURL("data:image/png;base64,abc")).toBe("data:image/png;base64,abc");
  });
});
