import React, { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { QRCodeSVG } from "qrcode.react";
import * as api from "../../api/client";
import * as admin from "../../api/admin";
import { getPublicOrigin } from "../../api/client";
import { setStoredPlayerSession } from "../../auth/playerSession";
import { ThemeToggleButton } from "../components/UtilityButtons";

type WinnerMode = "leader_only" | "vote_only";
type SituationTagMode = "only_selected" | "selected_plus_all" | "any";

type CreatedMatchSettings = {
  players: number;
  cards: number;
  limitLabel: string;
  winnerModeLabel: string;
  situationModeLabel: string;
  memeTagLabels: string[];
  situationTagLabels: string[];
};

type CounterInputProps = {
  value: number;
  min: number;
  max: number;
  ariaLabel: string;
  onChange: (value: number) => void;
};

const CounterInput: React.FC<CounterInputProps> = ({ value, min, max, ariaLabel, onChange }) => {
  const [draft, setDraft] = useState(String(value));

  useEffect(() => {
    setDraft(String(value));
  }, [value]);

  const commit = () => {
    const parsed = Number.parseInt(draft, 10);
    if (Number.isNaN(parsed)) {
      setDraft(String(value));
      return;
    }
    const next = Math.min(max, Math.max(min, parsed));
    onChange(next);
    setDraft(String(next));
  };

  return (
    <input
      type="number"
      className="counter-value counter-input"
      min={min}
      max={max}
      value={draft}
      aria-label={ariaLabel}
      onChange={(event) => {
        const nextDraft = event.currentTarget.value;
        setDraft(nextDraft);
        const parsed = Number.parseInt(nextDraft, 10);
        if (!Number.isNaN(parsed) && parsed >= min && parsed <= max) {
          onChange(parsed);
        }
      }}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          event.currentTarget.blur();
        }
      }}
    />
  );
};

export const CreateMatchPage: React.FC = () => {
	const [displayName, setDisplayName] = useState("");
  const [players, setPlayers] = useState(6);
  const [cards, setCards] = useState(6);
  const [usePlaytime, setUsePlaytime] = useState(false);
  const [situations, setSituations] = useState(15);
  const [playtimeMinutes, setPlaytimeMinutes] = useState(20);
  const [winnerMode, setWinnerMode] = useState<WinnerMode>("leader_only");
  const [showAdditional, setShowAdditional] = useState(false);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [inviteCode, setInviteCode] = useState<string | null>(null);
  const [inviteCopied, setInviteCopied] = useState(false);
  const [createdSettings, setCreatedSettings] = useState<CreatedMatchSettings | null>(null);
  const [tags, setTags] = useState<admin.Tag[]>([]);
  const [memeTagIds, setMemeTagIds] = useState<string[]>([]);
  const [situationTagIds, setSituationTagIds] = useState<string[]>([]);
  const [situationTagMode, setSituationTagMode] = useState<SituationTagMode>("only_selected");
  const [tagsInitialized, setTagsInitialized] = useState(false);
  const [memeTagPickerOpen, setMemeTagPickerOpen] = useState(false);
  const [situationTagPickerOpen, setSituationTagPickerOpen] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    admin
      .listPublicTags({ filterable: true })
      .then((list) => {
        const defaultMemeTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "meme" || t.appliesTo === "both"))
          .map((t) => t.id);
        const defaultSituationTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "situation" || t.appliesTo === "both"))
          .map((t) => t.id);
        setTags(list);
        setMemeTagIds(defaultMemeTags);
        setSituationTagIds(defaultSituationTags);
        if (defaultSituationTags.length === 0) {
          setSituationTagMode("any");
        }
      })
      .catch(() => setTags([]))
      .finally(() => setTagsInitialized(true));
  }, []);

  const toggleMemeTag = (id: string) => {
    setMemeTagIds((prev) =>
      prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id],
    );
  };

  const toggleSituationTag = (id: string) => {
    setSituationTagIds((prev) =>
      prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id],
    );
  };

  const pickRandomTags = () => {
    if (tags.length === 0) return;
    const pickFor = (pool: admin.Tag[]) => {
      const shuffled = [...pool].sort(() => Math.random() - 0.5);
      const playableAnchor = shuffled.find((tag) => tag.slug === "work-safe") ?? shuffled.find((tag) => tag.isSafeDefault);
      const randomPool = playableAnchor ? shuffled.filter((tag) => tag.id !== playableAnchor.id) : shuffled;
      return playableAnchor
        ? [
            playableAnchor.id,
            ...randomPool.slice(0, Math.min(2, randomPool.length)).map((tag) => tag.id),
          ]
        : shuffled.slice(0, Math.max(1, Math.min(3, shuffled.length))).map((tag) => tag.id);
    };
    setMemeTagIds(pickFor(memeTags));
    setSituationTagIds(pickFor(situationTags));
  };

  const memeTags = tags.filter((tag) => tag.appliesTo === "meme" || tag.appliesTo === "both");
  const situationTags = tags.filter((tag) => tag.appliesTo === "situation" || tag.appliesTo === "both");
  const selectedMemeTags = memeTags.filter((tag) => memeTagIds.includes(tag.id));
  const selectableMemeTags = memeTags.filter((tag) => !memeTagIds.includes(tag.id));
  const selectedSituationTags = situationTags.filter((tag) => situationTagIds.includes(tag.id));
  const selectableSituationTags = situationTags.filter((tag) => !situationTagIds.includes(tag.id));
  const situationModeLabels: Record<SituationTagMode, string> = {
    only_selected: "Только выбранные по тегам",
    selected_plus_all: "Выбранные по тегам + все",
    any: "Любые ситуации",
  };
  const createdInviteUrl = inviteCode ? `${getPublicOrigin()}/match/${inviteCode}` : "";

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setInviteCode(null);
    setInviteCopied(false);
    setCreatedSettings(null);
    setCreating(true);

    try {
	  const organizerName = displayName.trim();
	  if (!organizerName) {
	    throw new Error("Введите имя организатора");
	  }
      if (situationTagMode === "only_selected" && situationTagIds.length === 0) {
        throw new Error("Выберите хотя бы один тег ситуации или смените режим ситуаций");
      }
      const body: any = {
		displayName: organizerName,
        maxPlayers: players,
        cardHandSize: cards,
        limitType: usePlaytime ? "playtime" : "situations",
        winnerMode,
        allowedTagIds: memeTagIds,
        memeTagIds,
        situationTagIds,
        situationTagMode,
      };
      if (usePlaytime) {
        body.timeLimitMinutes = playtimeMinutes;
      } else {
        body.situationLimit = situations;
      }

      const data = await api.createMatch(body);
	  setStoredPlayerSession(data.match.code, {
		playerId: data.player.id,
		token: data.playerToken,
      });
	  navigate(`/match/${data.match.code}/lobby`, { replace: true });
    } catch (err: any) {
      setError(err?.message ?? "Не удалось создать игру");
    } finally {
      setCreating(false);
    }
  };

  const setPlayersClamped = (n: number) => {
    setPlayers(Math.min(10, Math.max(2, n)));
  };

  const setCardsClamped = (n: number) => {
    setCards(Math.min(12, Math.max(3, n)));
  };

  const setSituationsClamped = (n: number) => {
    setSituations(Math.min(100, Math.max(5, n)));
  };

  const setPlaytimeMinutesClamped = (n: number) => {
    setPlaytimeMinutes(Math.min(60, Math.max(3, n)));
  };

  const copyInviteUrl = async () => {
    if (!createdInviteUrl) return;
    let copied = false;
    try {
      if (navigator.clipboard) {
        await navigator.clipboard.writeText(createdInviteUrl);
        copied = true;
      }
    } catch {
      copied = false;
    }

    if (!copied) {
      try {
        const input = document.createElement("textarea");
        input.value = createdInviteUrl;
        input.style.position = "fixed";
        input.style.left = "-9999px";
        document.body.appendChild(input);
        input.focus();
        input.select();
        document.execCommand("copy");
        input.remove();
        copied = true;
      } catch {
        copied = false;
      }
    }

    if (copied) {
      setInviteCopied(true);
      setTimeout(() => setInviteCopied(false), 1800);
    } else {
      setInviteCopied(false);
    }
  };

  if (inviteCode && createdSettings) {
    return (
      <div className="app-shell animate-fade-in">
        <main className="app-main animate-fade-in-up animate-slow">
          <section className="card">
            <header className="card-header">
              <div>
                <h2 className="card-title">Игра создана</h2>
                <button
                  type="button"
                  className="invite-copy-link"
                  onClick={copyInviteUrl}
                  title="Скопировать ссылку"
                >
                  {inviteCopied ? "Ссылка скопирована" : createdInviteUrl}
                </button>
              </div>
              <div className="card-actions">
                <Link to="/" className="btn-ghost">
                  ← На главную
                </Link>
                <ThemeToggleButton />
              </div>
            </header>

            <div className="created-match-layout">
              <div className="readonly-settings">
                <div className="readonly-setting-row">
                  <span className="field-label">Игроков</span>
                  <strong>{createdSettings.players}</strong>
                </div>
                <div className="readonly-setting-row">
                  <span className="field-label">Продолжительность</span>
                  <strong>{createdSettings.limitLabel}</strong>
                </div>
                <div className="readonly-setting-row">
                  <span className="field-label">Победителя выбирает</span>
                  <strong>{createdSettings.winnerModeLabel}</strong>
                </div>
                <div className="readonly-setting-row">
                  <span className="field-label">Мемов на руке</span>
                  <strong>{createdSettings.cards}</strong>
                </div>
                <div className="readonly-setting-row readonly-settings-wide">
                  <span className="field-label">Режим ситуаций</span>
                  <strong>{createdSettings.situationModeLabel}</strong>
                  {createdSettings.situationModeLabel !== situationModeLabels.any && (
                    <div className="pill-row">
                      {createdSettings.situationTagLabels.length > 0
                        ? createdSettings.situationTagLabels.map((label) => <span key={label} className="pill">{label}</span>)
                        : <span className="muted">Теги не выбраны</span>}
                    </div>
                  )}
                </div>
                <div className="readonly-setting-row readonly-settings-wide">
                  <span className="field-label">Теги мемов</span>
                  <div className="pill-row">
                    {createdSettings.memeTagLabels.length > 0
                      ? createdSettings.memeTagLabels.map((label) => <span key={label} className="pill">{label}</span>)
                      : <span className="muted">Без фильтра</span>}
                  </div>
                </div>
              </div>
              <div className="qr-card created-match-qr" aria-label="QR-код для входа">
                <div className="qr-card-badge">Подключиться</div>
                <QRCodeSVG value={createdInviteUrl} size={220} level="M" includeMargin />
              </div>
            </div>

            <div className="created-match-actions">
              <button
                type="button"
                className="btn"
                onClick={() => navigate(`/match/${inviteCode}`)}
              >
                Зайти с этого устройства
              </button>
              <button
                type="button"
                className="btn-secondary"
                onClick={() => navigate(`/match/${inviteCode}/table`)}
              >
                Сделать это устройство таблицей
              </button>
            </div>
          </section>
        </main>
      </div>
    );
  }

  return (
    <div className="app-shell animate-fade-in">
      <main className="app-main animate-fade-in-up animate-slow">
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title">Новая игра</h2>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">
                ← На главную
              </Link>
              <ThemeToggleButton />
            </div>
          </header>

          <form onSubmit={handleCreate}>
			<div className="field">
			  <label className="field-label" htmlFor="organizer-name">Имя организатора</label>
			  <input
				id="organizer-name"
				type="text"
				className="field-input"
				value={displayName}
				onChange={(event) => setDisplayName(event.currentTarget.value)}
				maxLength={50}
				required
				autoComplete="nickname"
			  />
			</div>
            <div className="create-primary-controls">
              <button
                type="button"
                className="btn-secondary counter-button"
                onClick={() => setPlayersClamped(players - 1)}
                disabled={players <= 2}
              >
                −
              </button>
              <CounterInput
                value={players}
                min={2}
                max={10}
                ariaLabel="Количество игроков"
                onChange={setPlayersClamped}
              />
              <button
                type="button"
                className="btn-secondary counter-button"
                onClick={() => setPlayersClamped(players + 1)}
                disabled={players >= 10}
              >
                +
              </button>
            </div>

            <div className="create-primary-actions">
              <button type="submit" className="btn" disabled={creating}>
                {creating ? "Создаём..." : "Создать игру"}
              </button>
              <button
                type="button"
                className="btn-secondary"
                aria-expanded={showAdditional}
                onClick={() => setShowAdditional(!showAdditional)}
              >
                Дополнительные настройки
              </button>
            </div>

            {showAdditional && (
              <div className="additional-settings-panel additional-settings-grid">
                <div className="create-settings-col">
                  <div className="field">
                    <label className="field-label">Мемов на руке</label>
                    <div className="counter-row">
                      <button type="button" className="btn-secondary counter-button" onClick={() => setCardsClamped(cards - 1)} disabled={cards <= 3}>−</button>
                      <CounterInput value={cards} min={3} max={12} ariaLabel="Мемов на руке" onChange={setCardsClamped} />
                      <button type="button" className="btn-secondary counter-button" onClick={() => setCardsClamped(cards + 1)} disabled={cards >= 12}>+</button>
                    </div>
                  </div>

                  <div className="field">
                    <label className="field-label">Тип игры</label>
                    <div className="pill-row">
                      <button type="button" className={`pill ${!usePlaytime ? "pill-active" : ""}`} onClick={() => setUsePlaytime(false)}>По ситуациям</button>
                      <button type="button" className={`pill ${usePlaytime ? "pill-active" : ""}`} onClick={() => setUsePlaytime(true)}>По времени</button>
                    </div>
                    {!usePlaytime ? (
                      <div className="field-inline">
                        <div className="counter-row">
                          <button type="button" className="btn-secondary counter-button" onClick={() => setSituationsClamped(situations - 1)} disabled={situations <= 5}>−</button>
                          <CounterInput value={situations} min={5} max={100} ariaLabel="Количество ситуаций" onChange={setSituationsClamped} />
                          <button type="button" className="btn-secondary counter-button" onClick={() => setSituationsClamped(situations + 1)} disabled={situations >= 100}>+</button>
                        </div>
                        <span className="field-inline-suffix">ситуаций</span>
                      </div>
                    ) : (
                      <div className="field-inline">
                        <div className="counter-row">
                          <button type="button" className="btn-secondary counter-button" onClick={() => setPlaytimeMinutesClamped(playtimeMinutes - 1)} disabled={playtimeMinutes <= 3}>−</button>
                          <CounterInput value={playtimeMinutes} min={3} max={60} ariaLabel="Продолжительность в минутах" onChange={setPlaytimeMinutesClamped} />
                          <button type="button" className="btn-secondary counter-button" onClick={() => setPlaytimeMinutesClamped(playtimeMinutes + 1)} disabled={playtimeMinutes >= 60}>+</button>
                        </div>
                        <span className="field-inline-suffix">минут</span>
                      </div>
                    )}
                  </div>

                  <div className="field">
                    <label className="field-label">Как выбирается победитель</label>
                    <div className="pill-row">
                      <button type="button" className={`pill ${winnerMode === "leader_only" ? "pill-active" : ""}`} onClick={() => setWinnerMode("leader_only")}>Только ведущий</button>
                      <button type="button" className={`pill ${winnerMode === "vote_only" ? "pill-active" : ""}`} onClick={() => setWinnerMode("vote_only")}>Только голосование</button>
                    </div>
                  </div>
                </div>

                <div className="create-settings-col">
                  {tagsInitialized && tags.length > 0 && (
                    <>
                      <div className="field">
                        <label className="field-label">Режим ситуаций</label>
                        <div className="pill-row">
                          {(["any", "only_selected", "selected_plus_all"] as SituationTagMode[]).map((mode) => (
                            <button
                              key={mode}
                              type="button"
                              className={`pill ${situationTagMode === mode ? "pill-active" : ""}`}
                              onClick={() => setSituationTagMode(mode)}
                            >
                              {situationModeLabels[mode]}
                            </button>
                          ))}
                        </div>
                      </div>

                      <div className="field">
                        <label className="field-label">Теги ситуаций</label>
                        <div className="tag-picker">
                          <div className="selected-tags">
                            {selectedSituationTags.length > 0
                              ? selectedSituationTags.map((t) => (
                                  <button key={t.id} type="button" className="pill pill-active tag-pill" onClick={() => toggleSituationTag(t.id)} title={`Убрать тег ${t.label}`}>
                                    <span>{t.label}</span>
                                    <span className="tag-pill-remove" aria-hidden="true">×</span>
                                  </button>
                                ))
                              : <span className="muted">Теги не выбраны</span>}
                          </div>
                          <button type="button" className="btn-icon" aria-label="Добавить тег ситуации" onClick={() => setSituationTagPickerOpen((open) => !open)}>+</button>
                        </div>
                        {situationTagPickerOpen && (
                          <select className="field-select tag-select" value="" onChange={(e) => {
                            if (!e.target.value) return;
                            toggleSituationTag(e.target.value);
                            setSituationTagPickerOpen(false);
                          }}>
                            <option value="">Выберите тег</option>
                            {selectableSituationTags.map((tag) => <option key={tag.id} value={tag.id}>{tag.label}</option>)}
                          </select>
                        )}
                      </div>

                      <div className="field">
                        <label className="field-label">Теги мемов</label>
                        <div className="tag-picker">
                          <div className="selected-tags">
                            {selectedMemeTags.length > 0
                              ? selectedMemeTags.map((t) => (
                                  <button key={t.id} type="button" className="pill pill-active tag-pill" onClick={() => toggleMemeTag(t.id)} title={`Убрать тег ${t.label}`}>
                                    <span>{t.label}</span>
                                    <span className="tag-pill-remove" aria-hidden="true">×</span>
                                  </button>
                                ))
                              : <span className="muted">Теги не выбраны</span>}
                          </div>
                          <button type="button" className="btn-icon" aria-label="Добавить тег" onClick={() => setMemeTagPickerOpen((open) => !open)}>+</button>
                        </div>
                        {memeTagPickerOpen && (
                          <select className="field-select tag-select" value="" onChange={(e) => {
                            if (!e.target.value) return;
                            toggleMemeTag(e.target.value);
                            setMemeTagPickerOpen(false);
                          }}>
                            <option value="">Выберите тег</option>
                            {selectableMemeTags.map((tag) => <option key={tag.id} value={tag.id}>{tag.label}</option>)}
                          </select>
                        )}
                      </div>

                      <div className="tag-actions">
                        <button type="button" className="btn-secondary" onClick={pickRandomTags}>Выбрать случайные теги</button>
                      </div>
                    </>
                  )}
                </div>
              </div>
            )}

            {error && (
              <p className="field-help" style={{ color: "#f97373", marginTop: "0.75rem" }}>
                {error}
              </p>
            )}

          </form>
        </section>
      </main>
    </div>
  );
};
