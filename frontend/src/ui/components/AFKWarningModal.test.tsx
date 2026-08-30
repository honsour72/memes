import React from "react";
import { act, render, renderHook, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AFKWarningModal, useIdleWarning } from "./AFKWarningModal";

describe("useIdleWarning", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("dismisses the warning as soon as activity resumes", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-08-30T12:00:00Z"));
    const { result } = renderHook(() => useIdleWarning(true));

    act(() => {
      vi.advanceTimersByTime(30 * 60 * 1000);
    });
    expect(result.current.show).toBe(true);

    act(() => {
      window.dispatchEvent(new Event("keydown"));
    });
    expect(result.current.show).toBe(false);
  });
});

describe("AFKWarningModal", () => {
  it("does not claim that the game will end automatically", () => {
    render(<AFKWarningModal show onDismiss={() => undefined} />);

    expect(screen.getByText(/Подтвердите, что продолжаете играть/)).toBeTruthy();
    expect(screen.queryByText(/игра завершится/i)).toBeNull();
  });
});
