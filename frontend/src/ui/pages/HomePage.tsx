import React from "react";
import { Link } from "react-router-dom";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const HomePage: React.FC = () => {
  return (
    <div className="app-shell home-page animate-fade-in">
      <header className="home-topbar">
        <Link className="home-wordmark" to="/" aria-label="Мемы — на главную">Мемы</Link>
        <ThemeToggleButton />
      </header>

      <main className="home-main animate-fade-in-up animate-slow">
        <section className="home-hero">
          <p className="home-kicker">Игра для одной комнаты и разных городов</p>
          <h1>Мемы</h1>
          <p className="home-intro">
            Соберите друзей, отвечайте мемами на ситуации и выбирайте самое смешное.
          </p>
          <div className="home-actions">
            <Link className="btn home-primary-action" to="/create">Создать игру</Link>
            <Link className="btn-secondary home-secondary-action" to="/join">Войти по коду</Link>
          </div>
        </section>
      </main>

      <footer className="home-footer">
        <Link to="/rules">Правила</Link>
        <Link to="/suggest">Предложить мем</Link>
        <a href="https://t.me/rogozen" target="_blank" rel="noreferrer">Связаться с автором</a>
      </footer>
    </div>
  );
};
