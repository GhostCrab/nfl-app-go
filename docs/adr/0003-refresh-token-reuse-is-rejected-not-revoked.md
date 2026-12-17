---
Status: accepted
---

# A reused refresh token is rejected, but doesn't revoke the agent connection

Each refresh rotates the token: the old one stops working. RFC 9700 §4.14.2 and OAuth 2.1 §4.3.1 go further. They treat a rotated token that comes back as theft and revoke the whole grant. We only reject it. The server keeps no rotated hashes, so a reused token looks the same as an unknown one and gets `invalid_grant`. Revoking on reuse would also end a club member's real agent whenever its host loses a refresh response or refreshes twice at once. An unattended agent, such as one that makes picks on a morning schedule, can't recover from that until the member signs in again.

## Considered Options

- **Revoke on reuse, with a few seconds' grace.** Rejected for now. It means keeping recent rotated hashes per connection, and choosing a grace window that would still catch a lost-response retry minutes later. It is the change to make if a stolen refresh token ever becomes a real worry.

## Consequences

- Whoever refreshes first with a stolen refresh token keeps the connection. The member's own host gets `invalid_grant`, signs in again, and makes a second connection. Both show in the member's list of connected agents, and revoking there is the remedy.
- Authorization codes are different. A replayed code does revoke the connection it made (OAuth 2.1 §4.1.3). A code lives five minutes and is exchanged once by design, so an honest host never replays one.
