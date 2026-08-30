import React from "react";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { ThemeProvider } from "../theme/ThemeProvider";
import { RulesPage } from "./RulesPage";

describe("RulesPage", () => {
  it("separates the organizer from the rotating leader and keeps the shared table optional", () => {
    render(
      <MemoryRouter>
        <ThemeProvider>
          <RulesPage />
        </ThemeProvider>
      </MemoryRouter>,
    );

    expect(screen.getByText(/Организатор отдельно управляет комнатой/)).toBeTruthy();
    expect(screen.getByText(/Отдельный телевизор не обязателен/)).toBeTruthy();
  });
});
