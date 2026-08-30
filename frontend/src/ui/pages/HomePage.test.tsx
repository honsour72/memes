import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";
import { App } from "../App";

describe("public entry", () => {
  beforeEach(() => localStorage.clear());

  it("keeps the home page focused on starting or joining a game", () => {
    render(
      <MemoryRouter>
        <App />
      </MemoryRouter>,
    );

    expect(screen.getByRole("heading", { name: "Мемы" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Создать игру" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Войти по коду" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Правила" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Предложить мем" })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /профиль/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /язык/i })).toBeNull();
  });

  it("does not expose the placeholder profile route", () => {
    render(
      <MemoryRouter initialEntries={["/profile"]}>
        <App />
      </MemoryRouter>,
    );

    expect(screen.queryByRole("heading", { name: "Моя статистика" })).toBeNull();
    expect(screen.getByRole("heading", { name: "Мемы" })).toBeTruthy();
  });
});
