# Club picks: one module for picks as a viewer may see them

Status: ready-for-agent

Vocabulary: [GLOSSARY.md](../../GLOSSARY.md) (**Reveal Time**, **Visitor**, **Admin Mode**, **Admin Correction**, **Kickoff**, **Void**).

## Problem Statement

Hiding picks until their Reveal Time is a step each caller has to remember. The dashboard page and five live updates each load, describe, filter, score and group the week's picks their own way, and some skip the filter:

- Postponing a game before its Reveal Time sends every member's pick on it to every open dashboard (reproduced).
- If the filter returns an error, the dashboard page and the Reveal Time refresh show every pick (read, not reproduced).
- The Reveal Time refresh fails to render every time, so revealed picks don't reach open dashboards (reproduced). Its target id is wrong as well.
- Member 0's saved picks never reach open dashboards, and a Visitor's live connection counts as member 0 (both reproduced). Fixing only the first would send member 0's hidden picks to every Visitor.
- A score update replaces Club Scores on every open dashboard, whichever week it shows, and drops members with no picks that week (read).
- One pick save uses a message number per connection from a shared count. With two dashboards open, each page sees a gap, never catches up, and refetches on every later message (read on both sides).

## Solution

One module in `services`, called club picks here, answers "this week's picks, as this viewer may see them". Pages, live updates, analytics and `/mcp` all read other members' picks through it. Code outside `services` has no way to read them unfiltered.

## Club rules (owner, 2026-12-21)

- Picks on a Tuesday game are revealed at its posted start time, like Monday and Wednesday games.
- A Visitor sees the dashboard as the club sees it, member names included, with picks hidden until Reveal Time. This already works and stays, so the site can be shown to people outside the club.
- In Admin Mode the admin sees every pick, hidden ones included. Outside it the admin sees what any other member sees.

## Interface

- **Viewer**: a club member, a Visitor, or the admin in Admin Mode. It is its own type, not an int. Its zero value is a Visitor, so a forgotten viewer sees the least. Only the admin's authenticated identity can produce the Admin Mode viewer.
- **A week for a viewer**: every club member's entry, members with no picks included. Each has the picks this viewer may see, ready to display; hidden counts by day; Game Day groups; and Club Score points.
- **A season for a viewer**: the visible picks, for analytics.
- **What was revealed between two moments**, for the timer.
- **Errors**: if picks can't be judged, the caller gets an error and no picks. A pick whose game is unknown is withheld.
- **Clock**: injected at construction. There is no setter on the running app and no invented game state.

Behind it: loading, naming, describing and grouping picks, the Reveal Time rules, and scores from `MemoryParlayScorer`.

A member's own picks for the pick form, reminders and scoring are a different question. They keep reading through `PickService` and the repositories.

## Live updates

- Every update carrying picks is rendered per viewer. Connections with the same viewer share one render.
- Each connection has its own message numbers with no gaps.
- At Reveal Time each viewer is sent the members' sections for that week. Section ids carry the season and week, so a page showing another week ignores them.
- Club Scores' id carries the season and week for the same reason.

## Testing

- The module is tested at its interface over a `mongotest` database with a fixed clock: each kind of viewer, before and after Reveal Time, for every weekday, Thanksgiving, a game under way, and a postponed game.
- Live updates are tested by listening on the real `/events` handler as a member, a Visitor and the admin.

## Out of scope

Daily Parlay scoring's shape, moving grading out of the live-update handler, merging the duplicated row templates, and Tuesday games in the pick form (mcp-server 16 covers Tuesday scoring).

## Decided without asking

- A game moved to a new day takes that day's Reveal Time, even if its picks had been seen before the move.
- Hidden counts include Tuesday.
- Analytics is the same page for everyone, so it always reads as a Visitor. `/mcp` always reads as the member, never in Admin Mode.

## Tickets

1. [One constructor for the pick wiring](../mcp-server/issues/14-one-pick-service-wiring.md) (mcp-server 14)
2. [01: Club picks module, used by the dashboard page](issues/01-club-picks-module-and-dashboard.md)
3. [02: The live stream knows its viewers](issues/02-live-stream-knows-its-viewers.md)
4. [03: Live updates read club picks](issues/03-live-updates-read-club-picks.md)
5. [04: Analytics and /mcp read club picks](issues/04-analytics-and-mcp-read-club-picks.md)
