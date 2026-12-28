# Ticket workflow

Tickets under `.scratch/<feature>/issues/` are worked one per session in a fixed **loop**. Open every message during the loop with the step marker, for example `📍 Ticket 02 · Step 3/5: grill open decisions`.

1. **Clear.** The owner runs `/clear`.
2. **Implement.** The owner runs `/implement <ticket path>`. Build it test-first. The ticket's acceptance list is the agreed set of seams; name any seam you add beyond it in Comments. Get `scripts/check.sh` passing, stage everything, and run the `mattpocock-skills:code-review` skill against `git diff --cached HEAD` with the ticket as its spec. Give the Spec reviewer the "Open decisions settled" sections of the resolved tickets this one builds on, as decisions already made, and every claim you made that a case is unreachable or that a mutation doesn't change behaviour, for it to check. Tell both reviewers the ticket's Comments and Status are written after the review. Then append a `## Comments` entry to the ticket listing:
   - what was built
   - the rules shown `guarded`, kept as the ticket's mutations file (`<ticket>.mutations` beside it) and run with `scripts/mutate.sh -f`. When every line mutates a `.go` file, run it alongside `scripts/check.sh`, since neither then changes the working tree. Rerun a test that fails there on its own before acting on it
   - **Deploy notes**: what reaching ops changes (new collections or indexes, startup steps that can stop the app, new public endpoints, `.env` or tunnel assumptions), and for each new failure whether it fails closed or exposes something
   - every **open decision** (judgement calls the ticket or spec left unsettled, deviations, follow-ups)

   Then set `Status: resolved` and commit.
3. **Grill open decisions.** Start this step yourself the moment step 2 commits: run the `grilling` and `domain-modeling` skills on the open decisions that are club rules (CLAUDE.md, "The owner decides club rules"), updating `GLOSSARY.md`, ADRs, the spec and later tickets as answers land. Before turning a decision into a ticket item, check whether the code already behaves that way; if it does, record it as confirmed, not as work. Settle the rest yourself under "Decided without asking". When a doc you write ranks a risk or priority for the club ("the most damaging bug", "never acceptable"), ask the owner here too, and record their answer with its date: agents size their work by that sentence. Commit when the frontier is empty. Before saying none are open, go through every line under "Decided without asking", and every case the feature leaves out. Ask about each one a member would notice in an ordinary season, and say how often it happens.
4. **Retro.** Prompt the owner to run `/retro`. Apply the changes they accept, then commit.
5. **Next.** When the ticket just resolved was the last open one under its spec, set the spec's `Status:` to `resolved`. State whether the work is ready to deploy, from the Deploy notes and any manual checks still open. Then name the next frontier ticket (its blockers all `resolved`) and give the owner the exact commands: `/clear`, then `/implement <path>`.

**Change CLAUDE.md only to correct a line your change made false.** A new fact about the code goes in a comment where the code is. `scripts/check.sh` limits the file's size, and only the owner raises the limit.

Commit directly on `main`, one commit per step, unless the owner names another branch. The pre-commit hook runs `scripts/check.sh --staged`; fix what it reports rather than bypassing it. 

**Push `main` once a task is complete**: a ticket when its step 3 has no open decisions left, the retro after its commit, and a change with no ticket after its commit. Push before saying anything is ready to deploy, since the Pi deploys what is on GitHub. If the push is refused because `main` moved, stop and tell the owner what is there, and leave the remote's history as it is.

**The GitHub repo is public**, `.scratch/` included. Tell the owner about an open weakness in the live site in the conversation, and commit only the fix.

## Deploying

The owner decides when to deploy, and either runs it or tells you to in that conversation. `ssh p5s` reaches the Pi from the PowerShell tool.

1. **Read what ships.** In `~/workspace/nfl-app-go` on the Pi, `git fetch`, then read the code changes in `HEAD..origin/main`: it can hold more than the work just finished.
2. **Check for live games.** The restart briefly drops every member's live connection. When a game is on, tell the owner and wait until the games end, unless they say the change is urgent.
3. **Deploy.** Run `git pull --ff-only && ./deploy.sh` there. There is no automatic rollback: when it exits 1, report the log lines it printed and ask.
4. **Check the live site.** The public login page answers 200, and every kind of error in the `nfl-app` log since the restart was also there before it. Report any new kind.

## Several tickets at once

When a spec's tickets are built side by side (`/implement-spec`), each ticket gets its own worktree from `scripts/worktree.sh <branch> <integration branch>`. The built-in worktree isolation refuses this repo (a `c:` vs `C:` path mismatch). Each worktree smokes on its own port.

- The integration branch gets a worktree of its own (`scripts/worktree.sh <integration branch> main`), so the owner's checkout stays on `main`.
- Each implementer subagent's prompt points at [implementer-brief.md](implementer-brief.md) and names its ticket, worktree and integration branch.
- The foundation ticket's notes list the shared helpers it provides (team list, record totals, grading, formatting), so the parallel tickets reuse them rather than each writing its own.
- Run `scripts/check.sh` after every merge into the integration branch, clean merges included: two branches can each add the same function and merge without a conflict into code that no longer builds.

## A small change with no ticket

`/clear`, then `/implement <plain description>`. It builds the change, runs `scripts/check.sh`, runs `mattpocock-skills:code-review`, and commits on `main`. There is no ticket, so there are no Comments, Deploy notes or grilling step: say any judgement call in the final message instead. The owner runs `/retro` afterwards if they want it.

Two records go in the same commit as the change:

- The rules shown `guarded`, in `.scratch/<feature>/<short-slug>.mutations` beside the feature's spec, or `.scratch/<short-slug>/` when there is none. `scripts/check.sh` then keeps them matching the code.
- When the change alters what a resolved spec describes, a dated "Added after the spec" section in that spec, saying what a member now sees.

A bug fix with no ticket: `/diagnosing-bugs <the specific symptom>`. It ends at its own cleanup checklist and runs no review, so once the fix is committed the owner runs `/mattpocock-skills:code-review HEAD~1`, then `/retro`.
