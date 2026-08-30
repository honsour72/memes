import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { ThemeToggleButton } from "../components/UtilityButtons";
import { ThemeProvider } from "./ThemeProvider";

describe("ThemeProvider", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });

  it("uses light by default and persists one-click dark mode", () => {
    render(
      <ThemeProvider>
        <ThemeToggleButton />
      </ThemeProvider>,
    );

    expect(document.documentElement.dataset.theme).toBe("light");
    fireEvent.click(screen.getByRole("button", { name: "Включить тёмную тему" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem("meme-game-theme")).toBe("dark");
  });

  it("ignores the removed system value", () => {
    localStorage.setItem("meme-game-theme", "system");
    render(
      <ThemeProvider>
        <span>ready</span>
      </ThemeProvider>,
    );

    expect(document.documentElement.dataset.theme).toBe("light");
  });
});
