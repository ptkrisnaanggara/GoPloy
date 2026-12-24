import type { ComposeTemplate } from "../templates"

export const analytics: ComposeTemplate[] = [
  {
    id: "matomo",
    title: "Matomo",
    description: "Full-featured website analytics",
    category: "analytics",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor runs the setup. The database fields are filled in already.",
    content: `services:
  matomo:
    image: matomo:5-apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      MATOMO_DATABASE_HOST: db
      MATOMO_DATABASE_ADAPTER: mysql
      MATOMO_DATABASE_TABLES_PREFIX: matomo_
      MATOMO_DATABASE_USERNAME: matomo
      MATOMO_DATABASE_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      MATOMO_DATABASE_DBNAME: matomo
    volumes:
      - data:/var/www/html

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: matomo
      MARIADB_USER: matomo
      MARIADB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      MARIADB_ROOT_PASSWORD: \${DB_ROOT_PASSWORD:?DB_ROOT_PASSWORD is required}
    volumes:
      - db:/var/lib/mysql
    healthcheck:
      test: ["CMD", "healthcheck.sh", "--connect", "--innodb_initialized"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  data:
  db:
`,
  },
  {
    id: "metabase",
    title: "Metabase",
    description: "Dashboards and questions on top of your databases",
    category: "analytics",
    port: 3000,
    secrets: ["DB_PASSWORD", "METABASE_ENCRYPTION_KEY"],
    note: "The first start takes a few minutes and needs about 2 GB of memory. Open the site right after: the first visitor creates the admin account.",
    content: `services:
  metabase:
    image: metabase/metabase:v0.66.x
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      MB_DB_TYPE: postgres
      MB_DB_HOST: db
      MB_DB_PORT: "5432"
      MB_DB_DBNAME: metabase
      MB_DB_USER: metabase
      MB_DB_PASS: \${DB_PASSWORD:?DB_PASSWORD is required}
      # Encrypts the passwords of the databases you connect. Keep it.
      MB_ENCRYPTION_SECRET_KEY: \${METABASE_ENCRYPTION_KEY:?METABASE_ENCRYPTION_KEY is required}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: metabase
      POSTGRES_USER: metabase
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "metabase", "-d", "metabase"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
  {
    id: "plausible",
    title: "Plausible",
    description: "Simple website analytics without cookies",
    category: "analytics",
    port: 8000,
    secrets: ["DB_PASSWORD", "PLAUSIBLE_SECRET", "CLICKHOUSE_PASSWORD"],
    secretLengths: { PLAUSIBLE_SECRET: 96 },
    note: "Set PLAUSIBLE_URL to the final address first. Then open the site right after the deploy: the first visitor creates the account. Needs about 2 GB of memory.",
    content: `services:
  plausible:
    image: ghcr.io/plausible/community-edition:v3.2.2
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      clickhouse:
        condition: service_healthy
    command: ["sh", "-c", "/entrypoint.sh db createdb && /entrypoint.sh db migrate && exec /entrypoint.sh run"]
    expose:
      - "8000"
    environment:
      # Public address, for example https://stats.example.com
      BASE_URL: \${PLAUSIBLE_URL:-http://localhost:8000}
      SECRET_KEY_BASE: \${PLAUSIBLE_SECRET:?PLAUSIBLE_SECRET is required}
      HTTP_PORT: "8000"
      # New accounts only by invitation, after the first one.
      DISABLE_REGISTRATION: invite_only
      DATABASE_URL: postgres://plausible:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/plausible
      CLICKHOUSE_DATABASE_URL: http://plausible:\${CLICKHOUSE_PASSWORD:?CLICKHOUSE_PASSWORD is required}@clickhouse:8123/plausible
    volumes:
      - data:/var/lib/plausible

  clickhouse:
    image: clickhouse/clickhouse-server:24.12-alpine
    restart: unless-stopped
    environment:
      CLICKHOUSE_DB: plausible
      CLICKHOUSE_USER: plausible
      CLICKHOUSE_PASSWORD: \${CLICKHOUSE_PASSWORD:?CLICKHOUSE_PASSWORD is required}
    volumes:
      - events:/var/lib/clickhouse
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8123/ping"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: plausible
      POSTGRES_USER: plausible
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "plausible", "-d", "plausible"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  data:
  events:
  db:
`,
  },
  {
    id: "umami",
    title: "Umami",
    description: "Privacy-friendly website analytics",
    category: "analytics",
    port: 3000,
    secrets: ["DB_PASSWORD", "APP_SECRET"],
    note: "Sign in as admin with the password umami, and change that password right after the deploy.",
    content: `services:
  umami:
    image: ghcr.io/umami-software/umami:3
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      DATABASE_URL: postgresql://umami:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/umami
      APP_SECRET: \${APP_SECRET:?APP_SECRET is required}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: umami
      POSTGRES_USER: umami
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "umami", "-d", "umami"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
]
