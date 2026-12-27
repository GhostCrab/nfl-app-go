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

**Status:** ready-for-agent

- [ ] With an unreachable mail server, and with email not set up, submitting a member's email shows the one answer. The response, its redirect address and the page it leads to contain no reset link or token
- [ ] A member's email, an unknown email and a failed send get the same status, redirect and message
- [ ] In production no log line contains a reset link or any part of a token, on a failed send or a completed reset. In development the link is logged, so a local reset still works
- [ ] Markup in any of the forgot-password page's address parameters never appears in the page, escaped or not
- [ ] The emailed link starts with `https://` when the request came through the proxy over HTTPS, and `http://` on a plain local run
- [ ] A browser signed in before a reset is refused on pages that need sign-in and treated as a Visitor on public pages. Other members' browsers are unaffected
- [ ] Signing in straight after the reset works, including within the same second
- [ ] Members who have not reset their password stay signed in through the deploy
- [ ] An agent connected before the reset can still use `/mcp` after it
- [ ] The startup log no longer says password resets show the link directly
- [ ] Each rule above is shown `guarded` by a mutation

## Notes

- **Seam:** Seam 2 (`httptest` against the real handlers and sign-in middleware, with a faked member store). A mail server address nothing listens on stands in for a failed send. The agent criterion needs the agent sign-in stores too.
- **Reproduce first:** both security problems were found by reading the code. Start with failing tests that show them.
- **Accepted:** a known email may take longer to answer than an unknown one, because the site is sending the email. Matching the timing is out of scope, and so is limiting how often resets can be requested.
