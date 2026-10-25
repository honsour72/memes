import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MemeImage } from "./MemeImage";

describe("MemeImage", () => {
  it("shows a loading indicator until the image loads instead of an empty black card", () => {
    render(<MemeImage src="/slow.webp" alt="Cheems" />);

    expect(screen.getByRole("status").textContent).toContain("Загружаем мем");
    fireEvent.load(screen.getByRole("img", { name: "Cheems" }));
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("replaces a broken image with a local accessible fallback", () => {
    const { rerender } = render(<MemeImage src="/broken.webp" alt="Мем Алисы" />);

    fireEvent.error(screen.getByRole("img", { name: "Мем Алисы" }));
    expect(screen.getByRole("img", { name: "Изображение не загрузилось" })).toBeTruthy();

    rerender(<MemeImage src="/working.webp" alt="Мем Боба" />);
    expect(screen.getByRole("img", { name: "Мем Боба" })).toBeTruthy();
  });
});
