import type { ComposeTemplate } from "../templates"

export const finance: ComposeTemplate[] = [
  {
    id: "actual-budget",
    title: "Actual Budget",
    description: "Envelope budgeting for personal finances",
    category: "finance",
    port: 5006,
    secrets: [],
    note: "Needs a domain with HTTPS. Open the site right after the deploy: the first visitor chooses the password.",
    content: `services:
  actual-budget:
    image: actualbudget/actual-server:26.12.0
    restart: unless-stopped
    expose:
      - "5006"
    volumes:
      - data:/data

volumes:
  data:
`,
  },
  {
    id: "firefly-iii",
    title: "Firefly III",
    description: "Personal finances with budgets and reports",
    category: "finance",
    port: 8080,
    secrets: ["DB_PASSWORD", "FIREFLY_KEY"],
    secretLengths: { FIREFLY_KEY: 32 },
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  firefly-iii:
    image: fireflyiii/core:version-6
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      APP_KEY: \${FIREFLY_KEY:?FIREFLY_KEY is required}
      # Public address, for example https://money.example.com
      APP_URL: \${FIREFLY_URL:-http://localhost:8080}
      TRUSTED_PROXIES: "**"
      TZ: \${TZ:-UTC}
      DB_CONNECTION: pgsql
      DB_HOST: db
      DB_PORT: "5432"
      DB_DATABASE: fireflyiii
      DB_USERNAME: fireflyiii
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - upload:/var/www/html/storage/upload

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: fireflyiii
      POSTGRES_USER: fireflyiii
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "fireflyiii", "-d", "fireflyiii"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  upload:
  db:
`,
  },
  {
    id: "wallos",
    title: "Wallos",
    description: "Keep track of subscriptions and their cost",
    category: "finance",
    port: 80,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  wallos:
    image: bellamy/wallos:6.2.0
    restart: unless-stopped
    expose:
      - "80"
    environment:
      TZ: \${TZ:-UTC}
    volumes:
      - db:/var/www/html/db
      - logos:/var/www/html/images/uploads/logos

volumes:
  db:
  logos:
`,
  },
]
