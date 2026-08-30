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
import { AdminPage } from "./pages/AdminPage";
import { RulesPage } from "./pages/RulesPage";
import { SuggestMemePage } from "./pages/SuggestMemePage";
import { ThemeProvider } from "./theme/ThemeProvider";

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
        <Route path="/admin" element={<AdminPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </ThemeProvider>
  );
};
