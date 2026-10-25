# Gameplay fixes, 25 October 2026

## Approved behavior

- The shared table shows memes without author captions. Author names remain in
  completed-round history and in the roster/scoreboard.
- A new round and switching hand/table return the viewport to the situation.
  Ordinary WebSocket updates do not interrupt the player's scroll position.
- Player count, hand size and game length are always visible when creating a
  match. Additional settings contain the soft round timer, winner mode and tags.
- The timer defaults to 60 seconds. It uses the server round start/deadline and
  server time so an incorrect device clock does not change the countdown.
  At zero it shows “Время вышло”; submissions and decisions remain available.
- Cards use bounded, square image frames and contain the full image. Loading
  images display a progress indicator instead of an empty black frame.
- Decorative horizontal separators are removed from the primary game screens.
  Transitions respect the device's reduced-motion preference.

## Results regression

Match `7PWEKNUJ` has scores 5, 3, 3, 3, 1. These agree with the 15 round
winners; `mary_jane` won round 1. Competition ranking produces places
1, 2, 2, 2, 5. The old podium sliced the first three *score groups* but rendered
only places 1–3, silently losing the group at place 5. The podium now partitions
by actual place, keeping every participant visible. Ties are explained on screen.

## Migration

The released baseline remains unchanged. `002_round_timer.sql` adds only
`matches.round_time_limit_seconds`, with a default of 60 and an allowed value
of 0 (disabled) or 15–600 seconds. Existing matches, rounds, scores and uploads
are preserved. Rolling back to the previous binary does not require dropping
the additional column.

## Deferred: saved games

Add “Сохранить игру” and a completed-games list only after personal accounts
and Google sign-in exist. The account must own the saved-game link; guest
player tokens must not be treated as a cross-game user identity. The existing
public results/history URL continues to work in the meantime.

## Image investigation

The Cheems image used in round 13 of `7PWEKNUJ` is a valid 1139×1138 PNG,
about 1 MB. A fresh request during investigation returned HTTP 200. The exact
cause of the reported mobile delay cannot be recovered from that request;
the confirmed UI defect was the missing loading indicator.
