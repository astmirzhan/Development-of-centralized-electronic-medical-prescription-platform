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

## How sign-in works

- Tokens are kept in httpOnly cookies, so browser code cannot read them.
- Browser code calls `/api/...`. The Next.js server adds the token and passes the request to the Go API.
- An expired access token is renewed on the server. Parallel requests share one renewal, because a refresh token works only once.
- Every portal page calls `requireRole()`. A user with another role is sent to `/403`.
