import { lazy, Suspense, useState, useEffect } from "react";
import { Link, NavLink, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { App, Button, ConfigProvider, Drawer, Form, Input, Space, Spin, theme } from "antd";
import ruRU from "antd/locale/ru_RU";
import {
  AppstoreOutlined,
  ArrowRightOutlined,
  BarChartOutlined,
  CheckCircleOutlined,
  FileTextOutlined,
  HomeOutlined,
  InboxOutlined,
  LogoutOutlined,
  MenuOutlined,
  MoonOutlined,
  PictureOutlined,
  ReloadOutlined,
  SunOutlined,
  TagsOutlined,
} from "@ant-design/icons";
import { useTheme } from "../theme/ThemeProvider";
import * as api from "../../api/admin";
import { Failure, useAction, useLoad, Waiting } from "./admin/session";
import { GameSummary } from "./admin/GameSummary";
import "../styles/admin.css";

const Games = lazy(() => import("./admin/Games").then((m) => ({ default: m.Games })));
const Memes = lazy(() => import("./admin/Memes").then((m) => ({ default: m.Memes })));
const Situations = lazy(() => import("./admin/Catalog").then((m) => ({ default: m.Situations })));
const Tags = lazy(() => import("./admin/Catalog").then((m) => ({ default: m.Tags })));
const Suggestions = lazy(() => import("./admin/Catalog").then((m) => ({ default: m.Suggestions })));

const sections = [
  { path: "/admin", title: "Обзор", icon: <AppstoreOutlined /> },
  { path: "/admin/games", title: "Игры", icon: <BarChartOutlined /> },
  { path: "/admin/memes", title: "Мемы", icon: <PictureOutlined /> },
  { path: "/admin/situations", title: "Ситуации", icon: <FileTextOutlined /> },
  { path: "/admin/tags", title: "Теги", icon: <TagsOutlined /> },
  { path: "/admin/suggestions", title: "Предложения", icon: <InboxOutlined /> },
];
export default function AdminPage() {
  const { theme: mode } = useTheme();
  const dark = mode === "dark";
  return (
    <ConfigProvider
      locale={ruRU}
      theme={{
        algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          fontFamily: "var(--font-family)",
          fontSize: 15,
          borderRadius: 9,
          controlHeight: 40,
          colorPrimary: dark ? "#c8ed4a" : "#475d0d",
          colorLink: dark ? "#d9ff43" : "#485e0d",
          colorText: dark ? "#f2eee2" : "#181812",
          colorBgContainer: dark ? "#1b1d17" : "#fffdf7",
          colorBgElevated: dark ? "#25271f" : "#fffdf7",
          colorTextPlaceholder: dark ? "#aaa597" : "#777468",
          colorBorder: dark ? "#515448" : "#d3cfc4",
        },
        components: {
          Button: {
            colorPrimary: "#d9ff43",
            colorPrimaryHover: "#c6ef31",
            colorPrimaryActive: "#b9d938",
            primaryColor: "#181812",
            primaryShadow: "none",
            fontWeight: 600,
          },
          Table: { headerBg: dark ? "#282a22" : "#f6f4eb" },
          Segmented: { itemSelectedBg: dark ? "#434733" : "#fffef9" },
        },
      }}
    >
      <App>
        <Session />
      </App>
    </ConfigProvider>
  );
}
function Session() {
  const session = useLoad(api.getAdminSession, "session");
  const auth = useAction();
  const { theme: mode, setTheme } = useTheme();
  const dark = mode === "dark";
  const toggle = (
    <Button
      type="text"
      aria-label={dark ? "Светлая тема" : "Тёмная тема"}
      icon={dark ? <SunOutlined /> : <MoonOutlined />}
      onClick={() => setTheme(dark ? "light" : "dark")}
    />
  );
  if (session.loading) return <Waiting />;
  if (!session.data)
    return (
      <main className="am-login">
        <section className="am-panel am-stack">
          <div className="am-between">
            <Brand />
            {toggle}
          </div>
          <h1>Вход в админку</h1>
          <Form
            layout="vertical"
            requiredMark={false}
            onFinish={({ username, password }) =>
              auth.run(() => api.loginAdmin({ username: username.trim(), password }), session.reload, "")
            }
          >
            <Form.Item
              name="username"
              label="Логин"
              rules={[{ required: true, whitespace: true, message: "Введите логин" }]}
            >
              <Input autoFocus autoComplete="username" />
            </Form.Item>
            <Form.Item name="password" label="Пароль" rules={[{ required: true, message: "Введите пароль" }]}>
              <Input.Password autoComplete="current-password" />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={auth.busy}>
              Войти
            </Button>
          </Form>
          <Failure
            error={auth.error ? "Проверьте логин и пароль и повторите вход." : session.error}
            retry={session.error ? session.reload : undefined}
          />
          <Link to="/">На главную</Link>
        </section>
      </main>
    );
  return (
    <Workspace
      toggle={toggle}
      logout={() => auth.run(api.logoutAdmin, session.reload, "")}
      error={auth.error}
    />
  );
}
function Brand() {
  return (
    <Link to="/admin" className="am-brand">
      <span>м.</span>Мемы <small>Админка</small>
    </Link>
  );
}
function Workspace({
  toggle,
  logout,
  error,
}: {
  toggle: React.ReactNode;
  logout: () => void;
  error: string;
}) {
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();
  useEffect(() => {
    window.scrollTo(0, 0);
    setOpen(false);
  }, [pathname]);
  const summary = useLoad(api.getAdminSummary, "overview");
  const info = summary.data;
  const counts: Record<string, number | undefined> = {
    "/admin/suggestions": info?.suggestionsPending,
    "/admin/memes": info?.memesActive,
    "/admin/situations": info?.situationsTotal,
    "/admin/tags": info?.tagsTotal,
  };
  const menu = (
    <nav aria-label="Разделы админки" className="am-nav">
      {sections.map((s) => (
        <NavLink key={s.path} to={s.path} end onClick={() => setOpen(false)}>
          {s.icon}
          {s.title}
          {counts[s.path] != null && <small>{counts[s.path]}</small>}
        </NavLink>
      ))}
    </nav>
  );
  const actions = (
    <div className="am-side-actions">
      <Link to="/">
        <HomeOutlined /> На главную
      </Link>
      <Button type="text" icon={<LogoutOutlined />} onClick={logout}>
        Выйти
      </Button>
    </div>
  );
  const refresh = { onChanged: summary.reload };
  const current = sections.find((s) => s.path === pathname.replace(/\/$/, "")) ?? sections[0];
  return (
    <div className="am-shell">
      <aside className="am-side">
        <Brand />
        {menu}
        {actions}
      </aside>
      <Drawer
        open={open}
        onClose={() => setOpen(false)}
        title={<Brand />}
        width="min(320px, 92vw)"
        placement="left"
      >
        {menu}
        {actions}
      </Drawer>
      <main className="am-main">
        <header className="am-header">
          <Button
            className="am-menu-button"
            type="text"
            icon={<MenuOutlined />}
            aria-label="Открыть меню"
            onClick={() => setOpen(true)}
          />
          <h1>{current.title}</h1>
          {toggle}
        </header>
        <Failure error={error || summary.error} retry={summary.error ? summary.reload : undefined} />
        <Suspense fallback={<Waiting />}>
          <Routes>
            <Route index element={<Overview info={info} reload={summary.reload} />} />
            <Route path="memes" element={<Memes {...refresh} />} />
            <Route path="situations" element={<Situations {...refresh} />} />
            <Route path="tags" element={<Tags {...refresh} />} />
            <Route path="suggestions" element={<Suggestions {...refresh} />} />
            <Route path="games" element={<Games />} />
            <Route path="*" element={<Navigate to="/admin" replace />} />
          </Routes>
        </Suspense>
      </main>
    </div>
  );
}
function Overview({ info, reload }: { info?: api.AdminSummary; reload: () => void }) {
  const report = useLoad(() => api.getGames({ period: "all", limit: 1, status: "completed" }), "all");
  return (
    <div className="am-flow">
      <div className="am-between">
        <h2>Игры за всё время</h2>
        <Button
          className="am-refresh"
          aria-label="Обновить"
          icon={<ReloadOutlined />}
          onClick={() => {
            reload();
            report.reload();
          }}
          loading={report.loading}
        >
          Обновить
        </Button>
      </div>
      <Failure error={report.error} retry={report.reload} />
      {report.data ? <GameSummary data={report.data} /> : report.loading && <Spin />}
      <Link className="am-link" to="/admin/games">
        Статистика, топы и список игр <ArrowRightOutlined />
      </Link>
      <h2>Контент</h2>
      <div className="am-overview">
        {[
          { index: 2, value: info?.memesActive, note: "активных · скрыто " + (info?.memesHidden ?? "—") },
          {
            index: 3,
            value: info?.situationsActive,
            note: "активных · скрыто " + (info?.situationsHidden ?? "—"),
          },
          { index: 4, value: info?.tagsTotal, note: "включая архив" },
          { index: 5, value: info?.suggestionsPending, note: "на проверке" },
        ].map(({ index, value, note }) => (
          <Link className="am-panel am-shortcut" key={index} to={sections[index].path}>
            <Space>
              {sections[index].icon}
              {sections[index].title}
            </Space>
            <strong>{value ?? "—"}</strong>
            <span>{note}</span>
            <ArrowRightOutlined />
          </Link>
        ))}
      </div>
      {info && (
        <div className="am-between am-panel">
          <Space>
            {info.suggestionsPending ? <InboxOutlined /> : <CheckCircleOutlined />}
            {info.suggestionsPending
              ? "Ожидают проверки · " + info.suggestionsPending
              : "Все предложения проверены"}
          </Space>
          <Link to="/admin/suggestions">
            К модерации <ArrowRightOutlined />
          </Link>
        </div>
      )}
    </div>
  );
}
