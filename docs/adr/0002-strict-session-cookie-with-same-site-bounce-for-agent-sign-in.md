---
Status: accepted
---

# The site's session cookie stays SameSite=Strict; agent sign-in bounces through the site to reach it

An agent host sends a club member to `/authorize` from its own site, which is a cross-site navigation, so browsers withhold the `SameSite=Strict` `auth_token` cookie and a signed-in club member looks signed out. We keep the cookie Strict. When `/authorize` sees no session, it answers with a page whose `Refresh` header (plus a Continue link) points back to the same request with a `same_site` marker. That navigation starts on the site, so the cookie arrives and a signed-in club member goes straight to the consent screen. Only a marked request that still has no session goes on to the login page.

## Considered Options

- **Switch the cookie to `SameSite=Lax`.** Rejected: simplest, but it loosens the whole site session for one flow. A cross-site GET would then carry the session cookie, so another site could, for example, log a member out through `GET /logout`.
- **Keep Strict and send everyone to the login page.** Rejected: a member already signed in would have to sign in again to connect each agent, which defeats "signed-in members skip straight to consent".

## Consequences

- One extra hop, with no JavaScript, on every agent sign-in that arrives without a visible session.
- It relies on browsers treating a `Refresh` navigation as same-site. Where one doesn't, the Continue link is a click, which always is.
- Tests that model a browser must withhold the Strict cookie on cross-site navigations, as `mcpserver/oauth_test.go` does. Go's cookie jar ignores SameSite and would hide a regression.
