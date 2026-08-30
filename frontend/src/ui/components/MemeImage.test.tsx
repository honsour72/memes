import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MemeImage } from "./MemeImage";

describe("MemeImage", () => {
  it("replaces a broken image with a local accessible fallback", () => {
    const { rerender } = render(<MemeImage src="/broken.webp" alt="Мем Алисы" />);

    fireEvent.error(screen.getByRole("img", { name: "Мем Алисы" }));
    expect(screen.getByRole("img", { name: "Изображение не загрузилось" })).toBeTruthy();

    rerender(<MemeImage src="/working.webp" alt="Мем Боба" />);
    expect(screen.getByRole("img", { name: "Мем Боба" })).toBeTruthy();
  });
});
