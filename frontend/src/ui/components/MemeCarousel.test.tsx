import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MemeCarousel } from "./MemeCarousel";

const hand = [
  { id: "meme-1", title: "Мем 1", imageUrl: "/static/meme-1.webp" },
  { id: "meme-2", title: "Мем 2", imageUrl: "/static/meme-2.webp" },
];

describe("MemeCarousel", () => {
  it("does not select a card in read-only mode", () => {
    const onSelect = vi.fn();
    render(<MemeCarousel items={hand} readOnly onSelect={onSelect} />);

    const first = screen.getByRole("button", { name: "Мем 1" });
    fireEvent.click(first);

    expect(onSelect).not.toHaveBeenCalled();
    expect(first.getAttribute("aria-disabled")).toBe("true");
  });

  it("selects an enabled card and supports arrow-key focus", () => {
    const onSelect = vi.fn();
    render(<MemeCarousel items={hand} selectedId="meme-1" onSelect={onSelect} />);

    const first = screen.getByRole("button", { name: "Мем 1" });
    const second = screen.getByRole("button", { name: "Мем 2" });
    first.focus();
    fireEvent.keyDown(first, { key: "ArrowRight" });
    expect(document.activeElement).toBe(second);

    fireEvent.click(second);
    expect(onSelect).toHaveBeenCalledWith("meme-2");
  });
});
