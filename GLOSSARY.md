# NFL Parlay Club

A pick'em pool where club members pick NFL games against the spread or the total, and each game day's picks must win together as a parlay to score.

## Language

### Picks and scoring

**Club Member**:
A person in the pool who makes picks and is scored on them. "Player" is an accepted synonym; the app never deals with NFL players.
_Avoid_: Account (for the person; the site's "account page" names a page and is fine), user (in domain prose)

**Visitor**:
Anyone looking at the site without signing in. A visitor sees the dashboard and **Analytics** as the club sees them, with every **Pick** hidden until its **Reveal Time**, and cannot make picks.
_Avoid_: Guest, anonymous user, member 0

**Pick**:
A club member's prediction on one game: either a Spread Pick or an Over/Under Pick. A single game can carry one of each.
_Avoid_: Bet, selection

**Spread Pick**:
A pick of one team to cover the game's point spread.

**Over/Under Pick**:
A pick that the game's combined score lands over or under the posted total.
_Avoid_: Totals pick, O/U (in prose)

**Locked Line**:
The spread and total a week's picks are graded against, frozen at a set time before that week's first game so every club member is graded on the same numbers. Making a pick does not lock a line. A game added to a week after its Locked Line has taken effect has no line and is **Off the board**.
_Avoid_: Final line, closing line

**Off the board**:
A game with no line once its week's **Locked Line** has taken effect. It cannot be picked, except through an **Admin Correction**. A pick made on it before then stays as it is.
_Avoid_: Unpickable, no line (as a name)

**Push**:
A pick whose game lands exactly on the Locked Line, so it neither wins nor loses. It counts toward a Daily Parlay's two-pick minimum but earns no point.
_Avoid_: Tie

**Void**:
A pick whose game is postponed or cancelled, so it is never graded. It scores like a **Push**: it counts toward a Daily Parlay's two-pick minimum but earns no point. A postponed game that is later replayed comes back as a new game, picked on its own. If the game is later reported as played after all, its picks are graded on the result. The admin can change or remove a Void pick through an **Admin Correction**.
_Avoid_: Cancelled pick, no action

**Game Day**:
The set of games whose posted start times fall on the same Pacific-time calendar date. The unit a Daily Parlay is scored over. A game moved to a new start time belongs to the Game Day of its new time, and picks already made on it go with it.
_Avoid_: Slate, matchday

**Daily Parlay**:
All of a club member's picks on one game day, which score only if none lose and none are pending, and require at least two picks.
_Avoid_: Weekly parlay (legacy only)

**Reveal Time**:
The moment other club members, and any **Visitor**, can first see a club member's pick on a game. Before it the pick is hidden from everyone except the club member who made it and the admin in **Admin Mode**. It depends on the game's day: the posted start time for Monday, Tuesday and Wednesday games, 5 PM PT on Thursday (10 AM PT on Thanksgiving), 10 AM PT Saturday for Friday and Saturday games, and 10 AM PT Sunday for Sunday games. Once a game reaches **Kickoff**, its picks are visible. A game postponed or cancelled before then keeps its Reveal Time.
_Avoid_: Visibility deadline, unlock time

**Kickoff**:
The moment a game is reported as under way, which can come after its posted start time. A **Pick** on a game can be made, changed or removed only before the game's **Kickoff**, except through an **Admin Correction**.
_Avoid_: Game start, start time

**Admin Mode**:
The view the club's admin switches on to look after the club. In it the admin sees every pick, hidden ones included, and can make an **Admin Correction**. Outside it the admin, who may also play, sees what any other club member sees.

**Admin Correction**:
A change the club's admin makes in **Admin Mode** to a **Club Member**'s picks, to fix a mistake. It can touch any game of the week, before or after **Kickoff**.

### Live games

**Play Label**:
The few words beside a live game, and beside each visible **Pick** on it, that say what just happened: a score, an interception, a lost fumble, a missed field goal, or a labelled score taken back. It names the team that scored, gained the ball or missed the kick. A score's label stays until the kickoff that follows it has been played, and any other until the next play. A timeout never replaces it. Ordinary plays have none, and neither does a turnover on downs.
_Avoid_: Last play, big play, alert

### Reminders

**Pick Alert**:
A notice that a club member has fewer than two picks on today's game day while at least one of today's games has yet to reach its posted start time. Two picks on a single game satisfy it, and a **Void** pick counts. It goes out as an email, which the code calls a pick reminder. The email greets the member by name, says how many picks they have and that two are needed for the day to count, lists today's games with Pacific start times, and says picks lock at **Kickoff**. Its wording is plain, with no emoji.
_Avoid_: Missing picks

### Agents

**Agent**:
An AI assistant a club member connects to the club so it can read their picks and make picks for them. It acts as that one club member and no one else.
_Avoid_: Integration, bot, app

**Agent Host**:
The product that runs an agent and signs it in to the club, such as claude.ai, Claude Code or Cursor. One agent host can carry agents for many club members.
_Avoid_: Client (in domain prose), app

**Agent Connection**:
One agent a club member approved on the consent screen. It is what the club member sees in their list of connected agents, and what revoking ends. A club member can hold several, one per agent they connected. It stays connected while its agent keeps using it, and ends when revoked.
_Avoid_: API key, session, integration

### Analytics

**Analytics**:
The page of NFL team and club records that members read when preparing their picks and looking back on past ones. It states records and never names a side to pick in a game.
_Avoid_: Advice, picks guide, leans

**Cover**:
A team's spread result in a game, graded against the **Locked Line**: it covers when its score beats the spread, and lands a **Push** when it matches it.
_Avoid_: Beat the line, win (for a spread result)

**Cover %**:
Covers divided by covers plus non-covers, for a team or a club member: **Push** and **Void** results are left out, and the full record always shows beside it. **Over %** is the same measure for games against their totals.
_Avoid_: Win %, ATS %

**Going into Week**:
**Analytics** as it stood before a week's games: that week's games, with every record counting only earlier weeks. Going into week 1, every record, team and club alike, counts last season's final records, labelled as such. A finished season ends at **Season Final**, which counts every week and lists no games. Members can step no further than the current week, and a season still being played has no **Season Final** yet.
_Avoid_: Whole season, week filter

**Game Days hit**:
How many of a club member's **Game Days** scored, out of those they played, in the weeks **Analytics** counts. A day whose pick is still ungraded after its game's posted start time counts in neither number until it is graded. Before 2025 the same count is **Parlays hit**, over each week's regular and bonus parlays.
_Avoid_: Win days, streak
