import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { formatRoundLabel, RoundHeader } from "./RoundHeader";

describe("RoundHeader", () => {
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
