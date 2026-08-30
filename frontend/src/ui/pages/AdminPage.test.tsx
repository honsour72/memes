import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as admin from "../../api/admin";
import { AdminPage } from "./AdminPage";

vi.mock("../../api/admin", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/admin")>();
  return {
    ...actual,
    getAdminSession: vi.fn(),
    getAdminSummary: vi.fn(),
    listAdminTags: vi.fn(),
  };
});

const summary: admin.AdminSummary = {
  memesTotal: 12,
  memesActive: 10,
  memesHidden: 2,
  situationsTotal: 8,
  situationsActive: 7,
  situationsHidden: 1,
  tagsTotal: 4,
  suggestionsTotal: 3,
  suggestionsPending: 2,
  matchesTotal: 5,
  matchesActive: 1,
};

function renderPage() {
  return render(
    <MemoryRouter>
      <AdminPage />
    </MemoryRouter>,
  );
}

describe("AdminPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(admin.getAdminSummary).mockResolvedValue(summary);
    vi.mocked(admin.listAdminTags).mockResolvedValue([]);
  });

  it("gives the login fields accessible names", async () => {
    vi.mocked(admin.getAdminSession).mockResolvedValue(false);
    renderPage();

    expect(await screen.findByRole("textbox", { name: "Логин" })).toBeTruthy();
    expect(screen.getByLabelText("Пароль")).toBeTruthy();
  });

  it("exposes the authenticated sections as tabs", async () => {
    vi.mocked(admin.getAdminSession).mockResolvedValue(true);
    renderPage();

    const tabs = await screen.findAllByRole("tab");
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      "Обзор",
      "Мемы 12",
      "Ситуации 8",
      "Теги 4",
      "Предложенное 2",
    ]);
    expect(screen.getByRole("tab", { name: "Обзор" }).getAttribute("aria-selected")).toBe("true");
  });

  it("keeps explicit-only tags visible to players", async () => {
    vi.mocked(admin.getAdminSession).mockResolvedValue(true);
    renderPage();

    fireEvent.click(await screen.findByRole("tab", { name: "Теги 4" }));
    const visibility = await screen.findByRole("checkbox", { name: "виден игрокам" });
    const mode = screen.getByRole("combobox", { name: "Режим включения нового тега" });

    fireEvent.change(mode, { target: { value: "explicit" } });

    expect((visibility as HTMLInputElement).checked).toBe(true);
    expect((visibility as HTMLInputElement).disabled).toBe(true);
  });
});
