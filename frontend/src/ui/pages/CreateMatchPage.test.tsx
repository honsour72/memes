import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api/client";
import * as admin from "../../api/admin";
import { getGuestDisplayName } from "../../auth/guestName";
import { getStoredPlayerSession } from "../../auth/playerSession";
import { CreateMatchPage } from "./CreateMatchPage";

vi.mock("../../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../api/client")>();
  return { ...actual, createMatch: vi.fn() };
});

vi.mock("../../api/admin", () => ({ listPublicTags: vi.fn() }));
vi.mock("../components/UtilityButtons", () => ({ ThemeToggleButton: () => null }));

function LocationProbe() {
  const location = useLocation();
  return <span data-testid="location">{location.pathname}</span>;
}

describe("CreateMatchPage", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    vi.mocked(admin.listPublicTags).mockResolvedValue([
      {
        id: "safe-tag",
        slug: "work-safe",
        label: "Безопасное",
        appliesTo: "both",
        isFilterable: true,
        isSafeDefault: true,
        requiresExplicitSelection: false,
        isActive: true,
      },
    ]);
    vi.mocked(api.createMatch).mockResolvedValue({
      match: {
        id: "match-1",
        code: "ABC12345",
        status: "waiting_for_players",
        maxPlayers: 6,
        cardHandSize: 6,
        winnerMode: "leader_only",
        allowedTagIds: [],
        memeTagIds: [],
        situationTagIds: [],
        situationTagMode: "any",
      },
      player: {
        id: "host-1",
        matchId: "match-1",
        displayName: "Alice",
        joinOrder: 1,
        score: 0,
        isActive: true,
      },
      playerToken: "host-token",
    });
  });

  it("creates the organizer session and navigates directly to the lobby", async () => {
    render(
      <MemoryRouter initialEntries={["/create"]}>
        <Routes>
          <Route path="/create" element={<CreateMatchPage />} />
          <Route path="*" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>,
    );

    fireEvent.change(await screen.findByLabelText("Имя организатора"), { target: { value: "  Alice  " } });
    fireEvent.click(screen.getByRole("button", { name: "Создать игру" }));

    await waitFor(() => expect(api.createMatch).toHaveBeenCalledWith(expect.objectContaining({ displayName: "Alice" })));
    expect(getStoredPlayerSession("ABC12345")).toEqual({ playerId: "host-1", token: "host-token" });
    expect(getGuestDisplayName()).toBe("Alice");
    expect((await screen.findByTestId("location")).textContent).toBe("/match/ABC12345/lobby");
  });

  it("prefills the organizer name and keeps it required", async () => {
    localStorage.setItem("meme-game-display-name", "Saved name");
    const { unmount } = render(
      <MemoryRouter initialEntries={["/create"]}>
        <CreateMatchPage />
      </MemoryRouter>,
    );

    expect((await screen.findByLabelText("Имя организатора") as HTMLInputElement).value).toBe("Saved name");
    unmount();

    localStorage.removeItem("meme-game-display-name");
    const { container } = render(
      <MemoryRouter initialEntries={["/create"]}>
        <CreateMatchPage />
      </MemoryRouter>,
    );
    fireEvent.submit(container.querySelector("form")!);

    expect(await screen.findByText("Введите имя организатора")).toBeTruthy();
    expect(api.createMatch).not.toHaveBeenCalled();
  });

  it("keeps explicitly restricted tags out of random selection", async () => {
    const tag: admin.Tag = {
      id: "ordinary", slug: "ordinary", label: "Обычные", appliesTo: "both",
      isFilterable: true, isSafeDefault: false, requiresExplicitSelection: false, isActive: true,
    };
    vi.mocked(admin.listPublicTags).mockResolvedValue([
      tag,
      { ...tag, id: "restricted", slug: "nsfw", label: "NSFW", requiresExplicitSelection: true },
    ]);
    render(<MemoryRouter><CreateMatchPage /></MemoryRouter>);
    fireEvent.change(screen.getByLabelText("Имя организатора"), { target: { value: "Alice" } });
    fireEvent.click(screen.getByText("Дополнительные настройки"));
    fireEvent.click(await screen.findByRole("button", { name: "Выбрать случайные теги" }));
    fireEvent.click(screen.getByRole("button", { name: "Создать игру" }));
    await waitFor(() => expect(api.createMatch).toHaveBeenCalledWith(expect.objectContaining({
      allowedTagIds: ["ordinary"], memeTagIds: ["ordinary"], situationTagIds: ["ordinary"],
    })));
  });

  it("falls back to unfiltered situations on a fresh database without tags", async () => {
    vi.mocked(admin.listPublicTags).mockResolvedValue([]);
    render(
      <MemoryRouter initialEntries={["/create"]}>
        <Routes>
          <Route path="/create" element={<CreateMatchPage />} />
          <Route path="*" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>,
    );

    fireEvent.change(await screen.findByLabelText("Имя организатора"), { target: { value: "Alice" } });
    await waitFor(() => expect(admin.listPublicTags).toHaveBeenCalled());
    fireEvent.click(screen.getByRole("button", { name: "Создать игру" }));

    await waitFor(() =>
      expect(api.createMatch).toHaveBeenCalledWith(expect.objectContaining({ situationTagMode: "any" })),
    );
  });
});
