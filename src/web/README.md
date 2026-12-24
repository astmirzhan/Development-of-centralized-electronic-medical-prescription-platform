# Web portals (Next.js)

Doctor, pharmacist, and admin portals. Design: [docs/08-ux-prototype.md](../../docs/08-ux-prototype.md). Tasks: DIP-23 (doctor, admin), DIP-24 (pharmacist).

## Run

Start the backend first (see the [root README](../../README.md)), then:

```bash
npm install
npm run dev      # http://localhost:3000
npm run lint
npm run build
```

The API address is read from `API_BASE_URL`, by default `http://localhost:8080`. To change it, create `src/web/.env.local`.

## Signing in development

A real signature needs NCALayer, which is not connected yet. For local work the Next.js server can create the test signature that the Go API accepts when `NCA_TEST_MODE=true`:

1. Copy `NCA_MOCK_SECRET` from the root `.env` to `src/web/.env.local`.
2. Run `npm run dev`. The button "Sign with Test Key" appears on a draft prescription.

It works only under `npm run dev`. The secret stays on the server, and in a production build the endpoint answers 404.

## How sign-in works

- Tokens are kept in httpOnly cookies, so browser code cannot read them.
- Browser code calls `/api/...`. The Next.js server adds the token and passes the request to the Go API.
- An expired access token is renewed on the server. Parallel requests share one renewal, because a refresh token works only once.
- Every portal page calls `requireRole()`. A user with another role is sent to `/403`.
