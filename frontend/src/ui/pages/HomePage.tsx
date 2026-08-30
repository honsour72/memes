import React from "react";
import { Link } from "react-router-dom";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const HomePage: React.FC = () => {
  return (
    <div className="app-shell animate-fade-in">
      <main className="app-main animate-fade-in-up animate-slow">
        <section className="card" style={{ maxWidth: "560px" }}>
          <header className="card-header">
            <div>
              <h1 className="hero-title">Мемы</h1>
            </div>
            <div className="card-actions">
              <ThemeToggleButton />
            </div>
          </header>

          <div className="field">
            <Link to="/create">
              <button className="btn" style={{ width: "100%" }}>
                Начать игру
              </button>
            </Link>
          </div>

          <div className="field">
            <Link to="/join">
              <button className="btn-secondary" style={{ width: "100%" }}>
                Войти по коду
              </button>
            </Link>
          </div>

          <div className="field">
            <Link to="/rules">
              <button className="btn-secondary" style={{ width: "100%" }}>
                Как играть?
              </button>
            </Link>
          </div>

          <div className="field">
            <a href="https://t.me/rogozen" target="_blank" rel="noreferrer">
              <button className="btn-secondary" style={{ width: "100%" }}>
                Связаться с автором
              </button>
            </a>
          </div>

        </section>
      </main>
    </div>
  );
};
