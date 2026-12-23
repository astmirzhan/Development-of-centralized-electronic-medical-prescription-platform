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
