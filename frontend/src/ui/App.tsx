import React from "react";
import { Routes, Route, Navigate } from "react-router-dom";
import { HomePage } from "./pages/HomePage";
import { CreateMatchPage } from "./pages/CreateMatchPage";
import { JoinByCodePage } from "./pages/JoinByCodePage";
import { JoinMatchPage } from "./pages/JoinMatchPage";
import { LobbyPage } from "./pages/LobbyPage";
import { PlayPage } from "./pages/PlayPage";
import { TableViewPage } from "./pages/TableViewPage";
import { ResultsPage } from "./pages/ResultsPage";
import { RulesPage } from "./pages/RulesPage";
import { SuggestMemePage } from "./pages/SuggestMemePage";
import { ThemeProvider } from "./theme/ThemeProvider";

const AdminPage = React.lazy(() => import("./pages/AdminPage"));

export const App: React.FC = () => {
  return (
    <ThemeProvider>
      <Routes>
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
        <Route
          path="/admin/*"
          element={
            <React.Suspense fallback={<p role="status">Загрузка…</p>}>
              <AdminPage />
            </React.Suspense>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </ThemeProvider>
  );
};
