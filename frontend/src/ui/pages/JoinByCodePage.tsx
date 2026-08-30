import React, { useState } from "react";
import { useNavigate, Link } from "react-router-dom";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const JoinByCodePage: React.FC = () => {
  const navigate = useNavigate();
  const [code, setCode] = useState("");

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const c = code.trim().toUpperCase();
    if (c) navigate(`/match/${c}`);
  };

  return (
    <div className="app-shell">
      <main className="app-main">
        <section className="card">
          <header className="card-header">
            <div>
              <h2 className="card-title">Войти по коду</h2>
              <p className="card-subtitle">Введите код из приглашения.</p>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">← На главную</Link>
              <ThemeToggleButton />
            </div>
          </header>
          <form onSubmit={handleSubmit}>
            <div className="field">
              <label className="field-label" htmlFor="join-code">Код комнаты</label>
              <input
                id="join-code"
                type="text"
                className="field-input"
                placeholder="Например, ABC12XYZ"
                value={code}
                onChange={(e) => setCode(e.target.value.toUpperCase())}
                maxLength={12}
                autoCapitalize="characters"
                autoComplete="off"
                spellCheck={false}
              />
            </div>
            <button type="submit" className="btn" disabled={!code.trim()}>
              Войти
            </button>
          </form>
        </section>
      </main>
    </div>
  );
};
