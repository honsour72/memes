import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { SessionLostPanel } from "./SessionLostPanel";

describe("SessionLostPanel", () => {
  it("offers a fresh join while the roster is still open", () => {
    render(
      <MemoryRouter>
        <SessionLostPanel code="ABC" matchStatus="waiting_for_players" />
      </MemoryRouter>,
    );

    expect(screen.getByRole("alert").textContent).toContain("Можно войти в комнату заново");
    expect(screen.getByRole("link", { name: "Войти заново" }).getAttribute("href")).toBe("/match/ABC");
  });

  it("keeps the shared table available after the roster locks", () => {
    render(
      <MemoryRouter>
        <SessionLostPanel code="ABC" matchStatus="in_progress" />
      </MemoryRouter>,
    );

    expect(screen.getByRole("alert").textContent).toContain("занять новое место нельзя");
    expect(screen.getByRole("link", { name: "Открыть общий стол" }).getAttribute("href")).toBe(
      "/match/ABC/table",
    );
  });
});
