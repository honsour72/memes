import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { InviteLink } from "./InviteLink";

describe("InviteLink", () => {
  const writeText = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
  });

  it("shows a room code and copies the full public URL", async () => {
    writeText.mockResolvedValue(undefined);
    render(<InviteLink code="ABCD" url="https://memes.example/match/ABCD" />);

    expect(screen.getByText("ABCD")).toBeTruthy();
    expect((screen.getByLabelText("Ссылка для входа") as HTMLInputElement).value).toBe(
      "https://memes.example/match/ABCD",
    );
    fireEvent.click(screen.getByRole("button", { name: "Копировать ссылку" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("https://memes.example/match/ABCD"));
    expect(screen.getByRole("button", { name: "Скопировано" })).toBeTruthy();
  });

  it("toggles a 200 pixel QR code", () => {
    const { container } = render(<InviteLink code="ABCD" url="https://memes.example/match/ABCD" />);

    expect(container.querySelector(".invite-qr svg")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Показать QR" }));
    expect(container.querySelector(".invite-qr svg")?.getAttribute("width")).toBe("200");
    expect(screen.getByRole("button", { name: "Скрыть QR" })).toBeTruthy();
  });

  it("keeps a selectable URL and explains clipboard failure", async () => {
    writeText.mockRejectedValue(new Error("clipboard denied"));
    render(<InviteLink code="ABCD" url="https://memes.example/match/ABCD" />);

    fireEvent.click(screen.getByRole("button", { name: "Копировать ссылку" }));
    expect(await screen.findByText("Скопируйте ссылку вручную")).toBeTruthy();
    expect(screen.getByLabelText("Ссылка для входа")).toBeTruthy();
  });
});
