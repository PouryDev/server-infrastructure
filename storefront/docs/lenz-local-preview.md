# Lenz Studio local preview

- Storefront: [lenz.localhost](http://lenz.localhost/)
- Lens with two try-on modes: [Mist Olive](http://lenz.localhost/products/lenz-olive)
- Model and per-image cost: [Admin → Try It On](http://lenz.localhost/admin/try-it-on)
- Demo admin: `09120000642`. Use the one-time code displayed by the local demo. Demo seller: `09120000641`.
- The six lens shades, prices, stock, descriptions and payment are demo data. The campaign portrait is synthetic. No real orders ship.

## Per-instance GapGPT setup

Open [Admin → Try It On](http://lenz.localhost/admin/try-it-on) and add the key in the **کلید API گپ‌جی‌پی‌تی** field. Save with **اتصال واقعی برای یک درخواست** enabled if you want to enable the real engine. No environment variable or restart is needed. Leave the key field empty to retain an existing key, or use **حذف کلید ذخیره‌شده** to remove it and disable the real engine. The API never sends the saved key back.

Each instance stores its own credential encrypted in PostgreSQL and writes an encrypted, non-expiring mirror to its Redis namespace on save. The engine reads the Redis mirror first and refills it from PostgreSQL on a miss. If Redis is temporarily unavailable, writes are reconciled after it returns. Redis revisions prevent a delayed refill from restoring a rotated or removed credential.

Saving does not contact GapGPT. Open a lens product, choose **پرو با عکس**, select your photo or the synthetic sample, check consent, then request the preview. The default `gpt-image-1-mini` is the economy candidate among the configured two-reference edit models. Actual availability, quality and billing for this account are unverified until the single request runs.

The site atomically reserves one provider attempt in the instance's PostgreSQL database before sending the edit. The attempt is not replayed after a provider error, disconnect or timeout. When the slot is spent, the local preview is still available. After a confirmed failed attempt, an administrator can explicitly open a new slot. This retains the failed attempt in the ledger and does not send an image or spend credit. An in-progress or successful attempt cannot be released. The panel includes the provider HTTP status and request ID when known. A 404 for one model does not prove that the edits route is absent or that a different model will work on the account. The provider request uses the model's small supported generation size at low quality, with one JPEG result, and returns a JPEG with a 480 px long edge. User photos are re-encoded in memory and aren't saved by Storefront. The admin ledger shows model, attempt state, and explicitly reported USD when provided, otherwise an estimate or unknown. The local mock and camera modes never send frames or photos to GapGPT.

## Local media

- Face Landmarker runs inside the browser with the self-hosted MediaPipe web runtime and model. Camera permission is requested on click, and tracks stop on close, mode change or page hide.
- Runtime source: [@mediapipe/tasks-vision 0.10.21](https://www.npmjs.com/package/@mediapipe/tasks-vision/v/0.10.21).
- Model source: [Face Landmarker float16, revision 1](https://storage.googleapis.com/mediapipe-models/face_landmarker/face_landmarker/float16/1/face_landmarker.task).
- Product cards and iris textures can be regenerated with `python3 storefront/scripts/lenz-fixtures.py` from the repository root.
- [GapGPT provider notes](https://aigap.app/platform-v2/docs/use-cases/openwebui) and [GapGPT model pricing](https://aigap.app/platform-v2/pricing) are the reference for supported models and estimates.
