# Owner order notification sender

`New(sharedVPNProxyURL, storefrontOrigin)` constructs the sender without opening a network connection. `Send(ctx, settings, order)` sends one plaintext successful-payment summary and an inline URL button to the authenticated seller order detail page. It excludes buyer identity, contact information, delivery address, and order notes.

Notifications are queued only after successful gateway verification, together with the committed paid order state. Unpaid checkout, callback receipt alone, failed verification, free zero-total orders, and already-paid historical orders do not generate notifications. A unique event per order prevents repeated or concurrent callbacks from enqueueing duplicates. This callback deduplication is distinct from messenger delivery: if the messenger accepts a message but the response is lost, transport retry can deliver the same queued message again.

Telegram always uses `gokit/vpn` with the explicitly supplied shared infrastructure proxy; an empty proxy is rejected and a VPN failure never switches to direct egress. Bale uses a separate direct transport that ignores process proxy variables. Bot API endpoints are fixed, redirects are rejected, and token-bearing URLs are not passed through HTTP telemetry wrappers. Only sanitized error codes and retry guidance leave the adapter.

Official API contracts checked on 2026-11-23:

- [Telegram sendMessage](https://core.telegram.org/bots/api#sendmessage), [inline keyboard](https://core.telegram.org/bots/api#inlinekeyboardmarkup), and [URL button](https://core.telegram.org/bots/api#inlinekeyboardbutton).
- [Bale Bot API](https://docs.bale.ai/): HTTPS requests use `https://tapi.bale.ai/bot<token>/<method>` with JSON bodies and a boolean `ok` result; `sendMessage` supports `reply_markup` with an inline keyboard URL button.

The tests use fake transports and a failing local CONNECT proxy. They do not send messages to a real Telegram or Bale bot.

Administrators can send a separately labelled connection test from the
integrations screen. `POST /api/admin/order-notifications/test` requires an
administrator session and CSRF token, accepts no routing or credential fields,
and uses only the stored connection. Testing is available while automatic order
notifications are disabled. Unsaved connection edits must be saved first.

A test is sent once, outside the order outbox, with no customer/order data. Its
result is successful only after the messenger acknowledges a message ID; errors
are classified without leaking tokens or provider descriptions. Tests are
limited to three per minute per store. They never create orders, retry
automatically, or affect successful-payment notification counters.
