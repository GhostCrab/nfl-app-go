# 01: Investigate what CLAUDE.md should carry

**What to build:** A report, `.scratch/agent-docs/report.md`, that says for every part of CLAUDE.md whether it stays, moves behind a pointer, becomes an automated check or goes, with the evidence for each. It also proposes what keeps the file from growing back. The owner reads it and picks; the changes themselves are later tickets.

CLAUDE.md loads into every session, so each line costs tokens and attention whether or not the work needs it. The owner asked for a full investigation, not a quick split (2026-12-27).

**What we know so far** (2026-12-27, commit `9a510d2`)

- It is 19.3 KB, up from 14.0 KB at `b0e5c8d` on 2026-12-16. 38 commits touched it in that time, 13 of them retros: each adds a line or two and nothing takes any away.
- The largest section is "Real-time" (about 2.8 KB), then "Working constraints" (2.1 KB) and "Commands" (2.0 KB).
- These grew most: "Working constraints" (0.8 to 2.1 KB), "Auth and routing" (0.4 to 1.5 KB) and "Real-time" (1.8 to 2.8 KB).
- The password-reset ticket needed almost nothing from "Real-time" or "Background work", and added a paragraph to "Auth and routing" that mostly repeats code comments.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Every section, and every rule or fact inside one, is listed with a verdict (stay, move, check, delete), its size and the reason
- [x] Each verdict rests on evidence: which past sessions used the fact, which mistake it was added to prevent (from git history and the resolved tickets), or how cheaply an agent finds it by looking
- [x] Every claim CLAUDE.md makes about the code is checked against the code, and the wrong or outdated ones are listed
- [x] Facts that CLAUDE.md repeats from code comments, README, CODING_STANDARDS, GLOSSARY or `docs/` are listed, each with the one place that should keep it
- [x] For each part that would move, the report gives the new file and the exact pointer line, and says what goes wrong if an agent misses the pointer
- [x] The report proposes a way to stop regrowth, such as a size limit in `scripts/check.sh` or a retro rule that an addition names what it replaces, and says what each option costs
- [x] It estimates the size of CLAUDE.md after the recommended changes
- [x] It ends with the follow-on tickets it recommends, smallest useful one first

## Notes

- **Session logs** are on the owner's machine, one `.jsonl` file per session, under the Claude projects folder for this repo. Quote only what a verdict needs, and leave out picks, emails and secrets.
- **The test for a line:** would an agent act differently without it? Where the logs can't say, a small trial can: the same task with and without the section. Trials with subagents cost real usage, so agree the number with the owner first.
- **Start from** the `writing-for-agents` skill, which defines pointers, load and what belongs behind one.
- **Also in scope:** the other files an agent always or often loads, which are CODING_STANDARDS.md, `docs/agents/` and the memory index. Moving text into one of those isn't a saving if it loads just as often.

## Comments

### 2026-12-27: investigated

**What was built**

- [report.md](../report.md): a verdict on every line of CLAUDE.md with its evidence, the thirteen lines that are wrong or misleading, the repeated facts, what moves, four ways to stop regrowth, and three follow-on tickets.
- `draft-claude-md.md` (since moved to CLAUDE.md by ticket 03): the replacement the report recommends, 5,382 bytes against 19,335. CLAUDE.md itself is unchanged.

**Correction to this ticket.** It blames retros for the growth. Since the 14.0 KB baseline, retros added 0.5 KB net and other commits 4.9 KB.

**Review.** Two reviewers checked the report and the draft against the code. They found four more wrong statements in CLAUDE.md, and five facts the first draft had dropped with no other home: the save function for picks, the older team lists, demo mode's separate block, the old `go vet` warnings and Admin Correction grading. All are now in.

**Mutations and deploy notes:** none. Only documents changed.

**Open decisions, for the owner to pick from the report**

1. Replace CLAUDE.md with the draft, or keep it and correct the thirteen lines.
2. The guard against regrowth: the report recommends a size limit in `scripts/check.sh` and a rule that tickets only correct CLAUDE.md.
3. Which of the three follow-on tickets to file.

None of these is a club rule.

**Decided without asking**

- No subagent trials were run, since the logs and the code settled every verdict. The first tickets after a change will show how agents do with the shorter file.
- Loading a folder's own CLAUDE.md was tested with temporary marker files, which are deleted. It didn't work for the way sessions here mostly read code, so the draft uses pointers.
- The draft names files in backticks and not as links: it's shorter, and `scripts/check.sh` checks both.
- Out-of-date statements found in the README, CODING_STANDARDS, two memory notes and three code comments are listed in the report and left as they are.
