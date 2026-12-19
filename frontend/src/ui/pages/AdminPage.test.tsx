import { act, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Routes, Route } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as admin from "../../api/admin";
import { ThemeProvider } from "../theme/ThemeProvider";
import AdminPage from "./AdminPage";

vi.mock("../../api/admin", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/admin")>();
  return {
    ...actual,
    getAdminSession: vi.fn(),
    listMemes: vi.fn(),
    getGames: vi.fn(),
    updateMeme: vi.fn(),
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

function renderPage(url = "/admin") {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <ThemeProvider>
        <Routes>
          <Route path="/admin/*" element={<AdminPage />} />
        </Routes>
      </ThemeProvider>
    </MemoryRouter>,
  );
}

describe("AdminPage", () => {
  afterEach(() => vi.unstubAllGlobals());
  beforeEach(() => {
    const computed = window.getComputedStyle.bind(window);
    // jsdom does not implement scrollbar pseudo-elements used by Ant's portal.
    vi.stubGlobal("getComputedStyle", (element: Element) => computed(element));
    vi.clearAllMocks();
    vi.stubGlobal("scrollTo", vi.fn());
    vi.stubGlobal(
      "matchMedia",
      vi.fn(() => ({
        matches: false,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    vi.mocked(admin.getAdminSession).mockResolvedValue(true);
    vi.mocked(admin.getAdminSummary).mockResolvedValue(summary);
    vi.mocked(admin.listAdminTags).mockResolvedValue([]);
    vi.mocked(admin.getGames).mockResolvedValue({
      completed: 9,
      inProgress: 1,
      waiting: 2,
      total: 9,
      avgRounds: 5,
      avgPlayers: 4,
      avgSeconds: 90,
      games: [],
      rated: [],
      frequent: [],
      memes: [],
    });
    vi.mocked(admin.listMemes).mockResolvedValue({
      total: 1,
      memes: [
        { id: "1", title: "Лиса", imageUrl: "/1", language: null, tagIds: [], tagSlugs: [], isActive: true },
      ],
    });
  });
  it("gates deep links before loading protected data", async () => {
    vi.mocked(admin.getAdminSession).mockResolvedValue(false);
    renderPage("/admin/games");
    expect(await screen.findByRole("textbox", { name: "Логин" })).toBeTruthy();
    expect(screen.getByLabelText("Пароль")).toBeTruthy();
    expect(admin.getGames).not.toHaveBeenCalled();
    expect(admin.getAdminSummary).not.toHaveBeenCalled();
  });
  it("links to each independently addressable page and shows games", async () => {
    renderPage();
    expect(await screen.findByText("1 мин 30 с")).toBeTruthy();
    const menu = screen.getByRole("navigation", { name: "Разделы админки" });
    expect(Array.from(menu.querySelectorAll("a")).map((a) => a.pathname)).toEqual([
      "/admin",
      "/admin/games",
      "/admin/memes",
      "/admin/situations",
      "/admin/tags",
      "/admin/suggestions",
    ]);
  });
  it("opens only active memes and uses the reversible visibility action", async () => {
    renderPage("/admin/memes");
    const hide = await screen.findByRole("button", { name: "Скрыть" });
    await act(async () => {
      fireEvent.click(hide);
    });
    expect(admin.listMemes).toHaveBeenCalledWith(expect.objectContaining({ status: "active" }));
    expect(admin.updateMeme).toHaveBeenCalledWith("1", { isActive: false });
    expect(screen.queryByText(/архив|удалить/i)).toBeNull();
  });
  it("restores shared filters before the first request", async () => {
    renderPage("/admin/memes?status=hidden&q=fox&page=2&tagId=abc");
    await screen.findByText("Лиса");
    expect(admin.listMemes).toHaveBeenNthCalledWith(1, {
      q: "fox",
      tagId: "abc",
      status: "hidden",
      offset: 24,
      limit: 24,
    });
  });
  it("keeps explicit-only tags visible to players", async () => {
    renderPage("/admin/tags");
    fireEvent.click(await screen.findByRole("button", { name: "Добавить тег" }));
    const visibility = await screen.findByRole("checkbox", { name: "Виден игрокам" });
    fireEvent.click(visibility);
    fireEvent.mouseDown(screen.getByRole("combobox", { name: "Режим включения" }));
    fireEvent.click((await screen.findAllByText("Только по выбору")).at(-1)!);
    expect((visibility as HTMLInputElement).checked).toBe(true);
    expect((visibility as HTMLInputElement).disabled).toBe(true);
  });
});
