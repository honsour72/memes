import React from "react";
import { Link } from "react-router-dom";
import { ActionLink, GameBar } from "../components/GameLayout";
import { ArrowRightOutlined } from "@ant-design/icons";

export const HomePage: React.FC = () => {
  return (
    <div className="app-shell home-page animate-fade-in">
      <GameBar />

      <main className="home-main animate-fade-in-up animate-slow">
        <section className="home-hero">
          <p className="home-kicker">Игра для одной комнаты и разных городов</p>
          <h1>Мемы</h1>
          <p className="home-intro">
            Соберите друзей, отвечайте мемами на ситуации и выбирайте самое смешное.
          </p>
          <div className="home-actions">
            <ActionLink type="primary" icon={<ArrowRightOutlined aria-hidden="true" />} to="/create">
              Создать игру
            </ActionLink>
            <ActionLink to="/join">Войти по коду</ActionLink>
          </div>
        </section>
      </main>

      <footer className="home-footer">
        <Link to="/rules">Правила</Link>
        <Link to="/suggest">Предложить мем</Link>
        <a href="https://t.me/rogozen" target="_blank" rel="noreferrer">
          Связаться с автором
        </a>
      </footer>
    </div>
  );
};
