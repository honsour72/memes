import { GameSummary, duration, number } from "./GameSummary";
import { Link, useNavigate } from "react-router-dom";
import { Button, Image, Segmented, Select, Space, Tag, Tabs } from "antd";
import { ArrowRightOutlined, ReloadOutlined, StarFilled } from "@ant-design/icons";
import {
  Blank,
  dateLabel,
  Failure,
  imageUrl,
  Pager,
  Records,
  Search,
  useLoad,
  usePage,
  Waiting,
} from "./shared";
import { getGames, type GameReport, type GameRow, type SituationRank } from "../../../api/admin";

const statusNames = { completed: "Завершена", waiting_for_players: "Лобби", in_progress: "Идёт" };
const dateNames = { completed: "Финиш", waiting_for_players: "Создана", in_progress: "Старт" };
function mode(row: GameRow) {
  return row.mode === "leader_only" ? "Ведущий" : "Голосование";
}
function badge(row: GameRow) {
  return (
    <Tag
      bordered={false}
      color={
        row.status === "in_progress" ? "green" : row.status === "waiting_for_players" ? "blue" : "default"
      }
    >
      {statusNames[row.status]}
    </Tag>
  );
}
const completed = (row: GameRow) => row.status === "completed";
const resultsPath = (row: GameRow) => `/match/${row.code}/results`;
function results(row: GameRow) {
  return completed(row) ? (
    <Link className="am-link" to={resultsPath(row)}>
      Итоги <ArrowRightOutlined />
    </Link>
  ) : null;
}
function TopSituations({ rows, rated = false }: { rows: SituationRank[]; rated?: boolean }) {
  if (!rows.length)
    return (
      <Blank>{rated ? "Пока нет ситуаций с тремя оценками" : "За этот период нет сыгранных ситуаций"}</Blank>
    );
  return (
    <ol className="am-ranks">
      {rows.map((item) => (
        <li key={item.id}>
          <span>{item.text}</span>
          {rated ? (
            <div>
              <strong>
                <StarFilled /> {number(item.rating)}
              </strong>
              <small>Оценок {item.ratings}</small>
            </div>
          ) : (
            <strong>Раундов {item.played}</strong>
          )}
        </li>
      ))}
    </ol>
  );
}
function Tops({ data, rank, change }: { data: GameReport; rank: string; change: (rank: string) => void }) {
  return (
    <section className="am-panel">
      <h2>Топ-10 за период</h2>
      <Tabs
        activeKey={rank}
        onChange={change}
        items={[
          {
            key: "memes",
            label: "Мемы",
            children: (
              <>
                <p className="am-note">
                  По числу побед. При ничьей каждый победитель получает по одной победе.
                </p>
                {data.memes.length ? (
                  <ol className="am-ranks">
                    {data.memes.map((item) => (
                      <li key={item.id}>
                        <Image
                          src={imageUrl(item.imageUrl)}
                          alt={item.title || "Мем"}
                          width={64}
                          height={64}
                          style={{ objectFit: "contain" }}
                        />
                        <span>{item.title || "Без названия"}</span>
                        <div>
                          <strong>Побед {item.wins}</strong>
                          <small>Сыграно {item.played}</small>
                        </div>
                      </li>
                    ))}
                  </ol>
                ) : (
                  <Blank>За этот период нет мемов с победами</Blank>
                )}
              </>
            ),
          },
          {
            key: "rated",
            label: "Оценки",
            children: (
              <>
                <p className="am-note">Ситуации с тремя и более оценками. Максимум 5 баллов.</p>
                <TopSituations rows={data.rated} rated />
              </>
            ),
          },
          {
            key: "frequent",
            label: "Частота",
            children: (
              <>
                <p className="am-note">Ситуации по числу сыгранных раундов.</p>
                <TopSituations rows={data.frequent} />
              </>
            ),
          },
        ]}
      />
      <small className="am-note">В топы входят раунды завершённых игр. Пропущенные раунды исключены.</small>
    </section>
  );
}
export function Games() {
  const page = usePage();
  const navigate = useNavigate();
  const period = page.oneOf("period", ["all", "7", "30"]);
  const status = page.oneOf("status", ["", ...Object.keys(statusNames)]);
  const query = { period, status, q: page.get("q"), ...page.range };
  const report = useLoad(() => getGames(query), JSON.stringify(query));
  const { data } = report;
  const tab = page.oneOf("tab", ["list", "tops"]);
  return (
    <div className="am-flow">
      <div className="am-between am-period">
        <Segmented
          aria-label="Период"
          value={period}
          options={[
            { value: "7", label: "7 дней" },
            { value: "30", label: "30 дней" },
            { value: "all", label: "Всё время" },
          ]}
          onChange={(v) => page.change({ period: String(v) })}
        />
        <Button
          icon={<ReloadOutlined />}
          aria-label="Обновить"
          loading={report.loading}
          onClick={report.reload}
        />
      </div>
      <Failure error={report.error} retry={report.reload} />
      {data && <GameSummary data={data} />}
      <div className="am-view">
        <Segmented
          value={tab}
          onChange={(v) => page.change({ tab: String(v), page: String(page.page) })}
          options={[
            { value: "list", label: "Список игр" },
            { value: "tops", label: "Топ-10" },
          ]}
        />
      </div>
      {tab === "list" ? (
        <section className="am-stack">
          <div className="am-filters">
            <Search page={page} placeholder="Поиск по коду" />
            <Select
              aria-label="Статус игры"
              value={status}
              options={[
                { value: "", label: "Все статусы" },
                ...Object.entries(statusNames).map(([value, label]) => ({ value, label })),
              ]}
              onChange={(v) => page.change({ status: v })}
            />
          </div>
          {report.loading && !data && <Waiting />}
          {data && (
            <>
              <Records
                rows={data.games.map((g) => ({ ...g, id: g.code }))}
                canOpen={completed}
                onOpen={(row) => navigate(resultsPath(row))}
                columns={[
                  { key: "code", title: "Код", render: (_, r) => <b>{r.code}</b> },
                  {
                    key: "date",
                    title: "Дата",
                    render: (_, r) => <span title={dateNames[r.status]}>{dateLabel(r.date)}</span>,
                  },
                  { key: "status", title: "Статус", render: (_, r) => badge(r) },
                  { key: "mode", title: "Режим", render: (_, r) => mode(r) },
                  { key: "players", title: "Игроки", dataIndex: "players" },
                  { key: "rounds", title: "Раунды", dataIndex: "rounds" },
                  { key: "time", title: "Время", render: (_, r) => duration(r.seconds) },
                  { key: "results", title: "Итоги", render: (_, r) => results(r) },
                ]}
                mobile={(r) => (
                  <>
                    <div className="am-between">
                      <strong>{r.code}</strong>
                      {badge(r)}
                    </div>
                    <span>
                      {dateNames[r.status]} · {dateLabel(r.date)}
                    </span>
                    <Space wrap>
                      Игроков {r.players} · Раундов {r.rounds} · {mode(r)}
                    </Space>
                    <div className="am-between">
                      {duration(r.seconds)}
                      {results(r)}
                    </div>
                  </>
                )}
              />
              <Pager page={page} total={data.total} />
            </>
          )}
        </section>
      ) : data ? (
        <Tops
          data={data}
          rank={page.oneOf("rank", ["memes", "rated", "frequent"])}
          change={(rank) => page.change({ rank, page: String(page.page) })}
        />
      ) : (
        report.loading && <Waiting />
      )}
    </div>
  );
}
