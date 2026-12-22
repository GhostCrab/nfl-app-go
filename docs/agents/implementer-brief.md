# Implementer brief

For a subagent building one ticket of a spec in its own worktree, while an orchestrator reviews and merges. Your prompt names the ticket, the worktree and the integration branch.

## Before you start

- Work only in your worktree, by absolute path: a new shell can open in the owner's checkout, which stays as it is.
- Confirm your branch contains the integration branch's tip. If it doesn't, and you have no work yet, `git reset --hard` onto it.
- Read the spec, your ticket, and the `## Comments` of the tickets yours is blocked by. They list the shared pieces to reuse.

## While you build

- Build test-first with the `mattpocock-skills:tdd` skill, at the seams the ticket's acceptance list names.
- The test Mongo must be up: a skipped database-backed test counts as not run.
- Run independent slow checks (test packages, smoke) side by side, and run one `scripts/mutate.sh -f` at a time, since it already runs several mutations at once. After changing a mutation, rerun it alone by its label.
- Leave the code review and any further subagents to the orchestrator.

## Finish

1. Show every rule you added `guarded`, in `<ticket>.mutations` beside the ticket.
2. Append the ticket's `## Comments` as step 2 of [ticket-workflow.md](ticket-workflow.md) describes, plus the shared pieces later tickets should reuse. Tick the acceptance boxes you verified and say why any other is open. The orchestrator sets `Status:`.
3. Commit on your branch, merge the integration branch's tip into it, and run `scripts/check.sh` again.
4. Report in under 250 words: branch and commit, the check's result, open boxes, anything skipped or unverified, and club-rule questions for the owner.
