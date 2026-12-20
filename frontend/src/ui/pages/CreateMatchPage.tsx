import React, { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import * as api from "../../api/client";
import * as admin from "../../api/admin";
import { getGuestDisplayName, setGuestDisplayName } from "../../auth/guestName";
import { setStoredPlayerSession } from "../../auth/playerSession";
import { Alert, Button, Collapse, Input, InputNumber, Select, Segmented, Space } from "antd";
import { MinusOutlined, PlusOutlined } from "@ant-design/icons";
import { FormPage } from "../components/GamePanels";

type WinnerMode = "leader_only" | "vote_only";
type SituationTagMode = "only_selected" | "selected_plus_all" | "any";

function Counter({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
}) {
  return (
    <div className="game-field">
      <span>{label}</span>
      <Space.Compact block>
        <Button
          aria-label={`Уменьшить — ${label}`}
          disabled={value <= min}
          onClick={() => onChange(value - 1)}
          icon={<MinusOutlined />}
        />
        <InputNumber
          min={min}
          max={max}
          precision={0}
          inputMode="numeric"
          aria-label={label}
          controls={false}
          value={value}
          onChange={(next) => {
            if (next !== null) onChange(next);
          }}
          onPressEnter={(event) => {
            event.preventDefault();
            event.currentTarget.blur();
          }}
        />
        <Button
          aria-label={`Увеличить — ${label}`}
          disabled={value >= max}
          onClick={() => onChange(value + 1)}
          icon={<PlusOutlined />}
        />
      </Space.Compact>
    </div>
  );
}

function TagPicker({
  label,
  tags,
  value,
  onChange,
}: {
  label: string;
  tags: admin.Tag[];
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  return (
    <div className="game-field">
      <span>{label}</span>
      <Select
        mode="multiple"
        aria-label={label}
        value={value}
        onChange={onChange}
        allowClear
        optionFilterProp="label"
        placeholder="Теги не выбраны"
        options={tags.map((t) => ({ label: t.label, value: t.id }))}
      />
    </div>
  );
}

export const CreateMatchPage: React.FC = () => {
  const [displayName, setDisplayName] = useState(getGuestDisplayName);
  const [players, setPlayers] = useState(6);
  const [cards, setCards] = useState(6);
  const [usePlaytime, setUsePlaytime] = useState(false);
  const [situations, setSituations] = useState(15);
  const [playtimeMinutes, setPlaytimeMinutes] = useState(20);
  const [winnerMode, setWinnerMode] = useState<WinnerMode>("leader_only");
  const [roundTimeLimitSeconds, setRoundTimeLimitSeconds] = useState(60);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tags, setTags] = useState<admin.Tag[]>([]);
  const [memeTagIds, setMemeTagIds] = useState<string[]>([]);
  const [situationTagIds, setSituationTagIds] = useState<string[]>([]);
  const [situationTagMode, setSituationTagMode] = useState<SituationTagMode>("any");
  const [tagsInitialized, setTagsInitialized] = useState(false);
  const [tagError, setTagError] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    let current = true;
    admin
      .listPublicTags({ filterable: true })
      .then((list) => {
        if (!current) return;
        const defaultMemeTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "meme" || t.appliesTo === "both"))
          .map((t) => t.id);
        const defaultSituationTags = list
          .filter((t) => t.isSafeDefault && (t.appliesTo === "situation" || t.appliesTo === "both"))
          .map((t) => t.id);
        setTags(list);
        setMemeTagIds(defaultMemeTags);
        setSituationTagIds(defaultSituationTags);
        if (defaultSituationTags.length > 0) {
          setSituationTagMode("only_selected");
        }
      })
      .catch(() => {
        if (current) setTagError(true);
      })
      .finally(() => {
        if (current) setTagsInitialized(true);
      });
    return () => {
      current = false;
    };
  }, []);

  const pickRandomTags = () => {
    if (tags.length === 0) return;
    const pickFor = (pool: admin.Tag[], selected: string[]) => {
      const explicit = pool
        .filter((t) => t.requiresExplicitSelection && selected.includes(t.id))
        .map((t) => t.id);
      const shuffled = pool.filter((t) => !t.requiresExplicitSelection).sort(() => Math.random() - 0.5);
      const playableAnchor =
        shuffled.find((tag) => tag.slug === "work-safe") ?? shuffled.find((tag) => tag.isSafeDefault);
      const randomPool = playableAnchor ? shuffled.filter((tag) => tag.id !== playableAnchor.id) : shuffled;
      const random = playableAnchor ? [playableAnchor, ...randomPool.slice(0, 2)] : shuffled.slice(0, 3);
      return [...explicit, ...random.map((tag) => tag.id)];
    };
    setMemeTagIds(pickFor(memeTags, memeTagIds));
    setSituationTagIds(pickFor(situationTags, situationTagIds));
  };

  const memeTags = tags.filter((tag) => tag.appliesTo === "meme" || tag.appliesTo === "both");
  const situationTags = tags.filter((tag) => tag.appliesTo === "situation" || tag.appliesTo === "both");
  const hasRandomTags = tags.some((tag) => !tag.requiresExplicitSelection);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (creating) return;
    setError(null);
    setCreating(true);

    try {
      const organizerName = displayName.trim();
      if (!organizerName) {
        throw new Error("Введите имя организатора");
      }
      if (!tagsInitialized) return;
      if (situationTagMode === "only_selected" && situationTagIds.length === 0) {
        throw new Error("Выберите хотя бы один тег ситуации или смените режим ситуаций");
      }
      const body: Parameters<typeof api.createMatch>[0] = {
        displayName: organizerName,
        maxPlayers: players,
        cardHandSize: cards,
        limitType: usePlaytime ? "playtime" : "situations",
        winnerMode,
        roundTimeLimitSeconds,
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
      setGuestDisplayName(organizerName);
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

  return (
    <FormPage title="Создать игру" wide>
      <form className="game-form create-form" onSubmit={handleCreate} noValidate>
        <div className="game-field">
          <label htmlFor="organizer-name">Имя организатора</label>
          <Input
            id="organizer-name"
            autoComplete="nickname"
            value={displayName}
            maxLength={50}
            onChange={(event) => setDisplayName(event.target.value)}
            required
          />
        </div>
        <div className="create-basic-settings">
          <Counter label="Количество игроков" min={2} max={10} value={players} onChange={setPlayers} />
          <Counter label="Мемов на руке" min={3} max={12} value={cards} onChange={setCards} />
          <div className="game-field">
            <span>Продолжительность игры</span>
            <Segmented
              block
              options={[
                { value: "rounds", label: "По ситуациям" },
                { value: "minutes", label: "По времени" },
              ]}
              value={usePlaytime ? "minutes" : "rounds"}
              onChange={(value) => setUsePlaytime(value === "minutes")}
            />
          </div>
          {usePlaytime ? (
            <Counter
              label="Продолжительность в минутах"
              min={3}
              max={60}
              value={playtimeMinutes}
              onChange={setPlaytimeMinutes}
            />
          ) : (
            <Counter
              label="Количество ситуаций"
              min={5}
              max={100}
              value={situations}
              onChange={setSituations}
            />
          )}
        </div>
        <Collapse
          ghost
          items={[
            {
              key: "more",
              label: "Дополнительные настройки",
              children: (
                <div className="additional-settings-grid">
                  <div className="game-field">
                    <label htmlFor="round-time-limit">Время на раунд</label>
                    <Select
                      id="round-time-limit"
                      value={roundTimeLimitSeconds}
                      onChange={setRoundTimeLimitSeconds}
                      options={[0, 30, 60, 90, 120, 180].map((value) => ({
                        label: value ? `${value} секунд` : "Без таймера",
                        value,
                      }))}
                    />
                    <small>После сигнала можно продолжить играть.</small>
                  </div>
                  <div className="game-field">
                    <span>Как выбирается победитель</span>
                    <div className="game-options">
                      {(["leader_only", "vote_only"] as const).map((mode) => (
                        <Button
                          key={mode}
                          type={winnerMode === mode ? "primary" : "default"}
                          aria-pressed={winnerMode === mode}
                          onClick={() => setWinnerMode(mode)}
                        >
                          {mode === "leader_only" ? "Только ведущий" : "Только голосование"}
                        </Button>
                      ))}
                    </div>
                  </div>
                  {tags.length > 0 && (
                    <>
                      <div className="game-field">
                        <label htmlFor="situation-mode">Режим ситуаций</label>
                        <Select
                          id="situation-mode"
                          value={situationTagMode}
                          onChange={setSituationTagMode}
                          options={[
                            { value: "any", label: "Любые ситуации" },
                            { value: "only_selected", label: "Только выбранные по тегам" },
                            { value: "selected_plus_all", label: "Выбранные по тегам + все" },
                          ]}
                        />
                      </div>
                      <TagPicker
                        label="Теги ситуаций"
                        tags={situationTags}
                        value={situationTagIds}
                        onChange={setSituationTagIds}
                      />
                      <TagPicker
                        label="Теги мемов"
                        tags={memeTags}
                        value={memeTagIds}
                        onChange={setMemeTagIds}
                      />
                      {hasRandomTags && <Button onClick={pickRandomTags}>Выбрать случайные теги</Button>}
                    </>
                  )}
                </div>
              ),
            },
          ]}
        />
        {tagError && (
          <Alert type="warning" message="Не удалось загрузить теги. Доступна игра без фильтров." />
        )}
        {error && <Alert showIcon type="error" message={error} />}
        <Button
          type="primary"
          htmlType="submit"
          disabled={!tagsInitialized || creating}
          loading={creating}
          block
        >
          Создать игру
        </Button>
      </form>
    </FormPage>
  );
};
