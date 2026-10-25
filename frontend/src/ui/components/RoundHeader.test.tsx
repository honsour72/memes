import { act, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { formatRoundLabel, RoundHeader } from "./RoundHeader";

describe("RoundHeader", () => {
  it("counts down from server time despite a wrong device clock and resets for the next round", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2030-01-01T12:00:00Z"));
    try {
      const view = render(<RoundHeader roundIndex={1} situation="Ситуация" deadlineAt="2026-10-25T12:01:00Z" serverTime="2026-10-25T12:00:30Z" />);
      expect(screen.getByRole("timer").textContent).toContain("0:30");
      act(() => { vi.advanceTimersByTime(31_000); });
      expect(screen.getByRole("status").textContent).toContain("Время вышло");
      view.rerender(<RoundHeader roundIndex={2} situation="Новая ситуация" deadlineAt="2026-10-25T12:02:00Z" serverTime="2026-10-25T12:01:00Z" />);
      expect(screen.getByRole("timer").textContent).toContain("1:00");
      expect(screen.queryByText("Время вышло")).toBeNull();
      view.unmount();
    } finally {
      vi.useRealTimers();
    }
  });

  it("returns to the situation on a new round or view, but not on ordinary state updates", () => {
    const scrollIntoView = vi.fn();
    const original = HTMLElement.prototype.scrollIntoView;
    HTMLElement.prototype.scrollIntoView = scrollIntoView;
    try {
      const view = render(<RoundHeader roundIndex={1} situation="Первая ситуация" viewKey="hand" />);
      expect(scrollIntoView).toHaveBeenCalledTimes(1);
      view.rerender(<RoundHeader roundIndex={1} situation="Первая ситуация" viewKey="hand" />);
      expect(scrollIntoView).toHaveBeenCalledTimes(1);
      view.rerender(<RoundHeader roundIndex={2} situation="Вторая ситуация" viewKey="hand" />);
      expect(scrollIntoView).toHaveBeenCalledTimes(2);
      view.rerender(<RoundHeader roundIndex={2} situation="Вторая ситуация" viewKey="table" />);
      expect(scrollIntoView).toHaveBeenCalledTimes(3);
    } finally {
      HTMLElement.prototype.scrollIntoView = original;
    }
  });

  it("formats a bounded round number", () => {
    expect(formatRoundLabel(3, 10)).toBe("Раунд 3 из 10");
    render(<RoundHeader roundIndex={3} situationLimit={10} situation="Когда созвон мог быть письмом" />);
    expect(screen.getByText("Раунд 3 из 10")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Когда созвон мог быть письмом" })).toBeTruthy();
  });

  it("omits a total for a time-limited game", () => {
    expect(formatRoundLabel(3)).toBe("Раунд 3");
  });
});
