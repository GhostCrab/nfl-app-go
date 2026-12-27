# Domain Docs

This repo has one domain context: `GLOSSARY.md` at the root for its terms, and `docs/adr/` for its decisions.

- **Before exploring an area**, read `GLOSSARY.md` and the ADRs that touch it.
- **When you name a domain concept** (an issue title, a proposal, a test name), use the glossary's term, never one it lists under _Avoid_. A concept it lacks means you're inventing language the project doesn't use, or there's a real gap to note for `/domain-modeling`.
- **When your output contradicts an ADR**, say so openly: _Contradicts ADR-0002 (Strict session cookie), but worth reopening because…_
