# Emily for Honeywell Buildings — Voqalize preview

A Chrome extension that puts Emily, a voice guide, on buildings.honeywell.com.
Her brain is in `../backend/`; see `../README.md` for running the whole demo.

1. `pnpm install --ignore-workspace && pnpm build` (needs `.env` with
   `VOQALIZE_AGENT_ID`, `VOQALIZE_PUBLISHABLE_KEY`, `VOQALIZE_API_BASE`).
2. Chrome → `chrome://extensions` → Developer mode → **Load unpacked** → `dist/`.
3. Open https://buildings.honeywell.com/us/en and press **Talk to Emily**.
