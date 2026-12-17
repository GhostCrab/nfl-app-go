---
Status: accepted
---

# MCP is served from the app itself, which acts as its own OAuth sign-in server

Club members want any AI agent (Claude, ChatGPT, Gemini, editor agents) to read games and picks, see Pick Alerts, and make picks on their behalf. We serve a remote MCP endpoint at `/mcp` from the existing Go server and have the app issue its own OAuth tokens, signed in through the existing email/password login page. We do this because remote MCP with OAuth is the one shape every major agent host accepts, and running it in-process means agent picks go through the same services as web picks: same kickoff locks, same visibility filtering, same SSE fan-out and scoring.

## Considered Options

- **Separate MCP service calling a JSON API.** Rejected: the app has almost no JSON API, so we would build two layers instead of one, and a second process would need its own path to SSE broadcasts.
- **Per-user API keys pasted into agent config.** Rejected: works only in developer tools (Claude Code, editors), not in consumer apps like claude.ai or ChatGPT connectors, which expect OAuth. Most club members aren't developers.
- **Local stdio MCP server.** Rejected: only usable on the machine it runs on, so no other club member could use it.

## Consequences

- The app now holds a second kind of credential. Agent tokens are stored hashed, separate from the 180-day browser cookie, and each club member can revoke them from a "Connected agents" list without being signed out of the site.
- MCP is unavailable in demo mode (no Mongo means no users, picks, or tokens).
