import React from "react";
import { Routes, Route, Navigate } from "react-router-dom";
import { HomePage } from "./pages/HomePage";
import { GameTheme } from "./theme/GameTheme";
import { ThemeProvider } from "./theme/ThemeProvider";

const CreateMatchPage = React.lazy(() =>
  import("./pages/CreateMatchPage").then((m) => ({ default: m.CreateMatchPage })),
);
const JoinByCodePage = React.lazy(() =>
  import("./pages/JoinByCodePage").then((m) => ({ default: m.JoinByCodePage })),
);
const JoinMatchPage = React.lazy(() =>
  import("./pages/JoinMatchPage").then((m) => ({ default: m.JoinMatchPage })),
);
const LobbyPage = React.lazy(() => import("./pages/LobbyPage").then((m) => ({ default: m.LobbyPage })));
const PlayPage = React.lazy(() => import("./pages/PlayPage").then((m) => ({ default: m.PlayPage })));
const TableViewPage = React.lazy(() =>
  import("./pages/TableViewPage").then((m) => ({ default: m.TableViewPage })),
);
const ResultsPage = React.lazy(() => import("./pages/ResultsPage").then((m) => ({ default: m.ResultsPage })));
const RulesPage = React.lazy(() => import("./pages/RulesPage").then((m) => ({ default: m.RulesPage })));
const SuggestMemePage = React.lazy(() =>
  import("./pages/SuggestMemePage").then((m) => ({ default: m.SuggestMemePage })),
);
const AdminPage = React.lazy(() => import("./pages/AdminPage"));

export const App: React.FC = () => {
  return (
    <ThemeProvider>
      <React.Suspense
        fallback={
          <p className="public-table-status" role="status">
            Загрузка…
          </p>
        }
      >
        <Routes>
          <Route element={<GameTheme />}>
            <Route path="/" element={<HomePage />} />
            <Route path="/create" element={<CreateMatchPage />} />
            <Route path="/join" element={<JoinByCodePage />} />
            <Route path="/match/:code" element={<JoinMatchPage />} />
            <Route path="/match/:code/lobby" element={<LobbyPage />} />
            <Route path="/match/:code/play" element={<PlayPage />} />
            <Route path="/match/:code/table" element={<TableViewPage />} />
            <Route path="/match/:code/results" element={<ResultsPage />} />
            <Route path="/rules" element={<RulesPage />} />
            <Route path="/suggest" element={<SuggestMemePage />} />
          </Route>
          <Route path="/admin/*" element={<AdminPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </React.Suspense>
    </ThemeProvider>
  );
};
