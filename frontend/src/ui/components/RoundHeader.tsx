type RoundHeaderProps = {
  roundIndex: number;
  situationLimit?: number;
  situation: string;
};

export function formatRoundLabel(roundIndex: number, situationLimit?: number): string {
  return situationLimit
    ? `Раунд ${roundIndex} из ${situationLimit}`
    : `Раунд ${roundIndex}`;
}

export const RoundHeader = ({ roundIndex, situationLimit, situation }: RoundHeaderProps) => (
  <header className="round-header">
    <p className="play-kicker">{formatRoundLabel(roundIndex, situationLimit)}</p>
    <h1>{situation}</h1>
  </header>
);
