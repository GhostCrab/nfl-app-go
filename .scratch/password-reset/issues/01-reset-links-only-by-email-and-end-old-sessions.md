# 01: Reset links only reach the member's inbox, and a reset signs out other browsers

**What to build:** A club member who forgets their password gets a reset link by email and nowhere else. Using it signs out every browser that was signed in to their account before.

Today the forgot-password form falls back to a "development mode" when the email fails to send or email isn't set up, on the live site too. It shows the working reset link to whoever filled in the form, so anyone who knows a member's email address could set that member's password. It also writes the link to the log. The same page puts text from its own web address into the HTML unescaped, so a crafted link to the site can run a script in a member's browser. The site's Content-Security-Policy allows inline scripts, so it doesn't stop this.

What a member sees after this ticket:

- **One answer.** The form gives the same message for a member's email, an unknown email and an email that failed to send: if the address belongs to a member, a reset link is on its way, and if nothing arrives, contact the club's admin. Today the wording differs, which tells anyone who is a member.
- **No link on the page**, in any environment. In development the link goes to the server log. In production it never does: a failed send logs the failure without the link or its token.
- **Only the page's own messages.** The page picks from a fixed set of messages and never shows text taken from the web address.
- **An `https://` link in the email** on the live site, which sits behind the proxy. Agent sign-in already works out its address this way. Local runs keep `http://`.
- **Old sessions end.** After a reset, a browser signed in before it is signed out on its next request and has to sign in with the new password. Today a sign-in lasts 6 months whatever happens to the password.
- **Agents stay connected.** A reset leaves the member's agent connections alone (owner's decision, 2026-12-27). The member can revoke them on their account page.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] With an unreachable mail server, and with email not set up, submitting a member's email shows the one answer. The response, its redirect address and the page it leads to contain no reset link or token
- [x] A member's email, an unknown email and a failed send get the same status, redirect and message
- [x] In production no log line contains a reset link or any part of a token, on a failed send or a completed reset. In development the link is logged, so a local reset still works
- [x] Markup in any of the forgot-password page's address parameters never appears in the page, escaped or not
- [x] The emailed link starts with `https://` when the request came through the proxy over HTTPS, and `http://` on a plain local run
- [x] A browser signed in before a reset is refused on pages that need sign-in and treated as a Visitor on public pages. Other members' browsers are unaffected
- [x] Signing in straight after the reset works, including within the same second
- [x] Members who have not reset their password stay signed in through the deploy
- [x] An agent connected before the reset can still use `/mcp` after it
- [x] The startup log no longer says password resets show the link directly
- [x] Each rule above is shown `guarded` by a mutation

## Notes

- **Seam:** Seam 2 (`httptest` against the real handlers and sign-in middleware, with a faked member store). A mail server address nothing listens on stands in for a failed send. The agent criterion needs the agent sign-in stores too.
- **Reproduce first:** both security problems were found by reading the code. Start with failing tests that show them.
- **Accepted:** a known email may take longer to answer than an unknown one, because the site is sending the email. Matching the timing is out of scope, and so is limiting how often resets can be requested.

## Comments

### 2026-12-27: built

**What was built**

- The forgot-password form gives one answer for a member, an unknown email and any kind of failed send. The page picks its message from a fixed set by a `status` parameter and shows nothing else from its address.
- The link goes to the member's inbox. It is also logged when `ENVIRONMENT=development` is set explicitly. It says `https://` behind the proxy, worked out by the same function agent sign-in uses (`middleware.SiteOrigin`).
- Each member has a session version, which a reset raises. A session carries the version it was signed in under and is refused once they differ. A session or member stored before this has none, which reads as 0, so the deploy signs nobody out.
- Both security problems, and the reusable link below, were shown by failing tests first.

**Seams.** Seam 2 as agreed. Added: Seam 3 for what a reset stores (`services/password_reset_mongo_test.go`), and unit tests of the email service and of the config setting.

**Guarded.** The 27 rules in the `.mutations` file beside this ticket. Three things have no line there:

- Agents staying connected. The reset code never touches agent connections, so breaking the rule takes edits in two files. A one-off overlay that did so failed `TestAnAgentStaysConnectedThroughAPasswordReset`.
- What `main.go` passes and logs. The startup wording is tested, but no test runs `main`, so one that logged the old line again would go unnoticed.
- The time limit on connecting to a mail server that never accepts, which no local address imitates reliably. The limit on a server that accepts and stays silent is guarded.

**Deploy notes**

- No new collection, index, endpoint or `.env` setting. Members gain a `sessionVersion` field when their document is next written.
- `deploy.sh` now starts a new line before adding `ENVIRONMENT=production`. Before, a `.env` with no final newline joined it to its last setting, which left the app in development mode. The Pi's log on 2026-12-27 says production, so it was not affected then.
- If email breaks, the page still says a link is on its way. The log line to look for is "Password reset email to ... was not sent". This fails closed: nobody gets a link.
- If the setting is lost, links are not logged. This fails closed too.

**Decided without asking**

- A used reset link stops working. Before, it could set the password again for the rest of its 24 hours, because clearing it never reached the database.
- A signed-out browser that submits the pick form, or opens it, goes to the login page. Before, nothing visible happened. Picks not yet submitted are lost.
- The site gives up on a mail server after 20 seconds and counts that as a failed send.
- A mail server that refuses the finished message counts as a failed send, for pick reminders too. Only its code is logged, since its words can quote the link.
- A dashboard already open when the password is reset keeps updating until it reconnects or loads a page.
- Asking for a second link still cancels the first, as before.
- A forgot-password request that reads the member just before a reset saves, and saves just after it, would undo the reset. The gap is about a millisecond, so it is accepted.

**Follow-ups, not done here**

- Sign-in and reset look an email up as a pattern, so an address containing `+` never matches. No seeded member has one.
- Seeded members start with a default password that is in the code and in the startup log. Anyone who never changed theirs still has it.
