import type { EnvVarRow } from "@/lib/create-service"

export interface ComposeTemplate {
  id: string
  title: string
  description: string
  /** Port the web service listens on; `expose` in the YAML declares the same one. */
  port: number
  /** Variables filled with a new random value for every service. */
  secrets: string[]
  /** What the operator has to know before the first visit. */
  note: string
  content: string
}

// Only the web service declares a port (`expose`): the server routes domains to
// it, and nothing is published on the node itself.
export const COMPOSE_TEMPLATES: ComposeTemplate[] = [
  {
    id: "uptime-kuma",
    title: "Uptime Kuma",
    description: "Monitors websites and servers, and alerts you when one is down",
    port: 3001,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  uptime-kuma:
    image: louislam/uptime-kuma:2
    restart: unless-stopped
    expose:
      - "3001"
    volumes:
      - data:/app/data

volumes:
  data:
`,
  },
  {
    id: "n8n",
    title: "n8n",
    description: "Workflow automation that connects apps and APIs",
    port: 5678,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the owner account.",
    content: `services:
  n8n:
    image: n8nio/n8n:2
    restart: unless-stopped
    expose:
      - "5678"
    environment:
      N8N_PROXY_HOPS: "1"
      # Set to true once the site has a domain with HTTPS.
      N8N_SECURE_COOKIE: \${N8N_SECURE_COOKIE:-false}
      # Public address for webhooks, for example https://n8n.example.com/
      N8N_WEBHOOK_URL: \${N8N_WEBHOOK_URL:-}
    volumes:
      - data:/home/node/.n8n

volumes:
  data:
`,
  },
  {
    id: "wordpress",
    title: "WordPress + MariaDB",
    description: "Website or blog with its own database",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD"],
    note: "WordPress remembers the address it is installed on, so open it on its final domain first. The first visitor creates the admin account.",
    content: `services:
  wordpress:
    image: wordpress:7
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      WORDPRESS_DB_HOST: db
      WORDPRESS_DB_NAME: wordpress
      WORDPRESS_DB_USER: wordpress
      WORDPRESS_DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - site:/var/www/html

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: wordpress
      MARIADB_USER: wordpress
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
  site:
  db:
`,
  },
  {
    id: "umami",
    title: "Umami",
    description: "Privacy-friendly website analytics",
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
  {
    id: "metabase",
    title: "Metabase",
    description: "Dashboards and questions on top of your databases",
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
    id: "vaultwarden",
    title: "Vaultwarden",
    description: "Password manager for the Bitwarden apps",
    port: 80,
    secrets: [],
    note: "Needs a domain with HTTPS: browsers refuse to create an account over HTTP. Anyone can sign up until you set SIGNUPS_ALLOWED=false.",
    content: `services:
  vaultwarden:
    image: vaultwarden/server:1.38.0
    restart: unless-stopped
    expose:
      - "80"
    environment:
      # Public address, for example https://vault.example.com
      DOMAIN: \${VAULTWARDEN_URL:-http://localhost}
      # Set to false once your own accounts exist.
      SIGNUPS_ALLOWED: \${SIGNUPS_ALLOWED:-true}
    volumes:
      - data:/data

volumes:
  data:
`,
  },
  {
    id: "nocodb",
    title: "NocoDB",
    description: "Spreadsheet interface on a real database",
    port: 8080,
    secrets: ["DB_PASSWORD", "NOCODB_JWT_SECRET"],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  nocodb:
    image: nocodb/nocodb:2026.12.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      NC_DB: pg://db:5432?u=nocodb&p=\${DB_PASSWORD:?DB_PASSWORD is required}&d=nocodb
      NC_AUTH_JWT_SECRET: \${NOCODB_JWT_SECRET:?NOCODB_JWT_SECRET is required}
    volumes:
      - data:/usr/app/data

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: nocodb
      POSTGRES_USER: nocodb
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "nocodb", "-d", "nocodb"]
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
    id: "gitea",
    title: "Gitea",
    description: "Lightweight Git server with issues and pull requests",
    port: 3000,
    secrets: ["DB_PASSWORD", "GITEA_SECRET_KEY"],
    note: "Open the site right after the deploy: the first account registered is the admin. Then set GITEA_DISABLE_REGISTRATION=true. Repositories are cloned over HTTP(S), not SSH.",
    content: `services:
  gitea:
    image: gitea/gitea:28
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      GITEA__database__DB_TYPE: postgres
      GITEA__database__HOST: db:5432
      GITEA__database__NAME: gitea
      GITEA__database__USER: gitea
      GITEA__database__PASSWD: \${DB_PASSWORD:?DB_PASSWORD is required}
      GITEA__security__INSTALL_LOCK: "true"
      # Encrypts two-factor secrets and access keys. Keep it.
      GITEA__security__SECRET_KEY: \${GITEA_SECRET_KEY:?GITEA_SECRET_KEY is required}
      # Public address, for example https://git.example.com/
      GITEA__server__ROOT_URL: \${GITEA_URL:-}
      GITEA__server__DISABLE_SSH: "true"
      # Set to true once your own accounts exist.
      GITEA__service__DISABLE_REGISTRATION: \${GITEA_DISABLE_REGISTRATION:-false}
    volumes:
      - data:/data

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: gitea
      POSTGRES_USER: gitea
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "gitea", "-d", "gitea"]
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
    id: "directus",
    title: "Directus",
    description: "Headless CMS and API for your data",
    port: 8055,
    secrets: ["DB_PASSWORD", "ADMIN_PASSWORD", "DIRECTUS_SECRET"],
    note: "Sign in as admin@example.com with ADMIN_PASSWORD. Set ADMIN_EMAIL before the first deploy to use your own address.",
    content: `services:
  directus:
    image: directus/directus:12
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8055"
    environment:
      SECRET: \${DIRECTUS_SECRET:?DIRECTUS_SECRET is required}
      DB_CLIENT: pg
      DB_HOST: db
      DB_PORT: "5432"
      DB_DATABASE: directus
      DB_USER: directus
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      ADMIN_EMAIL: \${ADMIN_EMAIL:-admin@example.com}
      ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, for example https://cms.example.com
      PUBLIC_URL: \${DIRECTUS_URL:-/}
    volumes:
      - uploads:/directus/uploads

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: directus
      POSTGRES_USER: directus
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "directus", "-d", "directus"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  uploads:
  db:
`,
  },
  {
    id: "ghost",
    title: "Ghost + MySQL",
    description: "Blog and newsletter",
    port: 2368,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD"],
    note: "Set GHOST_URL to the final address, because links use it. Then open /ghost right after the deploy: the first visitor creates the owner account.",
    content: `services:
  ghost:
    image: ghost:6
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "2368"
    environment:
      # Public address, for example https://blog.example.com
      url: \${GHOST_URL:-http://localhost:2368}
      # The image listens on IPv6, which fails on a server that has it turned off.
      server__host: 0.0.0.0
      database__client: mysql
      database__connection__host: db
      database__connection__database: ghost
      database__connection__user: ghost
      database__connection__password: \${DB_PASSWORD:?DB_PASSWORD is required}
      # Sign-in codes are sent by email; turn this on after setting up mail__*.
      security__staffDeviceVerification: "false"
    volumes:
      - content:/var/lib/ghost/content

  db:
    image: mysql:8.4
    restart: unless-stopped
    environment:
      MYSQL_DATABASE: ghost
      MYSQL_USER: ghost
      MYSQL_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      MYSQL_ROOT_PASSWORD: \${DB_ROOT_PASSWORD:?DB_ROOT_PASSWORD is required}
    volumes:
      - db:/var/lib/mysql
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "--silent"]
      start_period: 60s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  content:
  db:
`,
  },
  {
    id: "nextcloud",
    title: "Nextcloud + MariaDB",
    description: "File storage and sharing for your team",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD. The first start takes a minute or two.",
    content: `services:
  nextcloud:
    image: nextcloud:35-apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      MYSQL_HOST: db
      MYSQL_DATABASE: nextcloud
      MYSQL_USER: nextcloud
      MYSQL_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      NEXTCLOUD_ADMIN_USER: \${ADMIN_USER:-admin}
      NEXTCLOUD_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Only domains added to this service reach it, so any of them is accepted.
      NEXTCLOUD_TRUSTED_DOMAINS: \${NEXTCLOUD_TRUSTED_DOMAINS:-*}
      # Traefik, which says whether the visitor used HTTPS.
      TRUSTED_PROXIES: 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16
    volumes:
      - data:/var/www/html

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: nextcloud
      MARIADB_USER: nextcloud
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
    id: "grafana",
    title: "Grafana",
    description: "Dashboards for metrics and logs",
    port: 3000,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  grafana:
    image: grafana/grafana:13.4
    restart: unless-stopped
    expose:
      - "3000"
    environment:
      GF_SECURITY_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, used in alert and share links.
      GF_SERVER_ROOT_URL: \${GRAFANA_URL:-http://localhost:3000/}
    volumes:
      - data:/var/lib/grafana

volumes:
  data:
`,
  },
  {
    id: "open-webui",
    title: "Open WebUI",
    description: "Chat interface for OpenAI-compatible APIs and Ollama",
    port: 8080,
    secrets: ["WEBUI_SECRET_KEY"],
    note: "The image is several GB, so the first deploy is slow. Open the site right after: the first visitor creates the admin account.",
    content: `services:
  open-webui:
    image: ghcr.io/open-webui/open-webui:0.14
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      WEBUI_SECRET_KEY: \${WEBUI_SECRET_KEY:?WEBUI_SECRET_KEY is required}
      OPENAI_API_BASE_URL: \${OPENAI_API_BASE_URL:-https://api.openai.com/v1}
      OPENAI_API_KEY: \${OPENAI_API_KEY:-}
      # Address of an Ollama server, for example http://10.0.0.5:11434
      OLLAMA_BASE_URL: \${OLLAMA_BASE_URL:-}
    volumes:
      - data:/app/backend/data

volumes:
  data:
`,
  },
  {
    id: "listmonk",
    title: "listmonk",
    description: "Newsletters and mailing lists",
    port: 9000,
    secrets: ["DB_PASSWORD", "ADMIN_PASSWORD"],
    note: "Sign in at /admin as admin with ADMIN_PASSWORD, then set the root URL and your SMTP server under Settings.",
    content: `services:
  listmonk:
    image: listmonk/listmonk:v6.2.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    command:
      - sh
      - -c
      - >-
        ./listmonk --install --idempotent --yes --config '' &&
        ./listmonk --upgrade --yes --config '' &&
        exec ./listmonk --config ''
    expose:
      - "9000"
    environment:
      LISTMONK_app__address: 0.0.0.0:9000
      LISTMONK_db__host: db
      LISTMONK_db__port: "5432"
      LISTMONK_db__user: listmonk
      LISTMONK_db__password: \${DB_PASSWORD:?DB_PASSWORD is required}
      LISTMONK_db__database: listmonk
      LISTMONK_db__ssl_mode: disable
      LISTMONK_ADMIN_USER: \${ADMIN_USER:-admin}
      LISTMONK_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - uploads:/listmonk/uploads

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: listmonk
      POSTGRES_USER: listmonk
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "listmonk", "-d", "listmonk"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  uploads:
  db:
`,
  },
  {
    id: "stirling-pdf",
    title: "Stirling PDF",
    description: "Merge, split, convert and sign PDF files",
    port: 8080,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD. The first start takes about a minute.",
    content: `services:
  stirling-pdf:
    image: stirlingtools/stirling-pdf:3.6.2
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      SECURITY_ENABLELOGIN: "true"
      SECURITY_INITIALLOGIN_USERNAME: \${ADMIN_USER:-admin}
      SECURITY_INITIALLOGIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - configs:/configs

volumes:
  configs:
`,
  },
]

export const DEFAULT_ENV_VARS: EnvVarRow[] = [
  { key: "PORT", value: "8080" },
  { key: "NODE_ENV", value: "production" },
]

// 192 random bits as hex, so the value needs no quoting in .env or in a URL.
export function randomSecret(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(24))
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("")
}

export function templateEnvVars(template: ComposeTemplate): EnvVarRow[] {
  return template.secrets.map((key) => ({ key, value: randomSecret() }))
}

// Replaces the rows one source filled in with those of the next one, and keeps
// every other row the operator added.
export function swapEnvVars(
  rows: EnvVarRow[],
  previousKeys: string[],
  next: EnvVarRow[]
): EnvVarRow[] {
  const nextKeys = next.map((row) => row.key)
  return [
    ...next,
    ...rows.filter(
      (row) => !previousKeys.includes(row.key) && !nextKeys.includes(row.key)
    ),
  ]
}
