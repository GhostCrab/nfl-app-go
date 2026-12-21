"""Check that added lines leave team codes to their one home in models.

Reads a unified diff (-U0) on stdin and fails on any added line, outside the
home file, that:
  - compares a TeamID to 98 or 99 (under/over): models/pick.go decodes these
    (DeterminePickTypeFromLegacyTeamID, OverUnderSideFromLegacyTeamID)
  - spells "WAS": models/team_id.go maps WAS and WSH (ESPNTeamID, TeamAbbreviation)
  - builds an ESPN team logo URL: models/game.go has TeamLogoURL

Only added lines count, so legacy copies stay until someone moves them.
Tests, cmd/ and scripts/ are skipped. Run by scripts/check.sh.
"""
import re
import sys

RULES = [
    (re.compile(r"TeamID\D{0,30}\b(98|99)\b|\b(98|99)\b\D{0,30}TeamID"),
     "models/pick.go", "decode under/over with models.DeterminePickTypeFromLegacyTeamID or OverUnderSideFromLegacyTeamID"),
    (re.compile(r'"WAS"'),
     "models/team_id.go", "map Washington through models.ESPNTeamID / TeamAbbreviation"),
    (re.compile(r"teamlogos"),
     "models/game.go", "build logo URLs with models.TeamLogoURL"),
]


def skipped(path):
    return path.endswith("_test.go") or path.startswith(("cmd/", "scripts/"))


problems = []
path = None
for line in sys.stdin:
    if line.startswith("+++ "):
        target = line[4:].strip()
        path = target[2:] if target.startswith("b/") else target
        continue
    if not line.startswith("+") or path is None or skipped(path):
        continue
    for pattern, home, fix in RULES:
        if path != home and pattern.search(line):
            problems.append(f"{path}: {line[1:].strip()}\n    {fix}")

for p in problems:
    print(p)
sys.exit(1 if problems else 0)
