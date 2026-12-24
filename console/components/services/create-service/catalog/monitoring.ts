import type { ComposeTemplate } from "../templates"

export const monitoring: ComposeTemplate[] = [
  {
    id: "uptime-kuma",
    title: "Uptime Kuma",
    description: "Monitors websites and servers, and alerts you when one is down",
    category: "monitoring",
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
    id: "beszel",
    title: "Beszel",
    description: "Lightweight monitoring for many servers",
    category: "monitoring",
    port: 8090,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account. Then install the Beszel agent on the servers you want to watch.",
    content: `services:
  beszel:
    image: henrygd/beszel:0.21
    restart: unless-stopped
    expose:
      - "8090"
    volumes:
      - data:/beszel_data

volumes:
  data:
`,
  },
  {
    id: "changedetection",
    title: "changedetection.io",
    description: "Tells you when a web page changes",
    category: "monitoring",
    port: 5000,
    secrets: [],
    note: "It starts without a password: set one under Settings right after the deploy.",
    content: `services:
  changedetection:
    image: ghcr.io/dgtlmoon/changedetection.io:0.71.5
    restart: unless-stopped
    expose:
      - "5000"
    environment:
      # Public address, used in notifications.
      BASE_URL: \${CHANGEDETECTION_URL:-http://localhost:5000}
      USE_X_SETTINGS: "1"
    volumes:
      - data:/datastore

volumes:
  data:
`,
  },
  {
    id: "gotify",
    title: "Gotify",
    description: "Send push messages from your scripts and servers",
    category: "monitoring",
    port: 80,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  gotify:
    image: gotify/server:3.2
    restart: unless-stopped
    expose:
      - "80"
    environment:
      GOTIFY_DEFAULTUSER_NAME: \${ADMIN_USER:-admin}
      GOTIFY_DEFAULTUSER_PASS: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - data:/app/data

volumes:
  data:
`,
  },
  {
    id: "grafana",
    title: "Grafana",
    description: "Dashboards for metrics and logs",
    category: "monitoring",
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
    id: "healthchecks",
    title: "Healthchecks",
    description: "Alerts you when a cron job does not run",
    category: "monitoring",
    port: 8000,
    secrets: ["DB_PASSWORD", "HEALTHCHECKS_SECRET"],
    note: "Set HEALTHCHECKS_URL to the final address. Create your account with ./manage.py createsuperuser in the terminal of the container.",
    content: `services:
  healthchecks:
    image: healthchecks/healthchecks:v5.1
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8000"
    environment:
      SECRET_KEY: \${HEALTHCHECKS_SECRET:?HEALTHCHECKS_SECRET is required}
      DEBUG: "False"
      # Public address, for example https://checks.example.com
      SITE_ROOT: \${HEALTHCHECKS_URL:-http://localhost:8000}
      REGISTRATION_OPEN: \${HEALTHCHECKS_ALLOW_SIGNUP:-False}
      # Only domains added to this service reach it, so any of them is accepted.
      ALLOWED_HOSTS: "*"
      DB: postgres
      DB_HOST: db
      DB_NAME: healthchecks
      DB_USER: healthchecks
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: healthchecks
      POSTGRES_USER: healthchecks
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "healthchecks", "-d", "healthchecks"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
  {
    id: "ntfy",
    title: "ntfy",
    description: "Push notifications to your phone over HTTP",
    category: "monitoring",
    port: 80,
    secrets: [],
    note: "There is no sign-in: anyone who knows the name of a topic can read it, so pick names that are hard to guess. Set NTFY_ACCESS=deny-all to require accounts.",
    content: `services:
  ntfy:
    image: binwiederhier/ntfy:v2.39
    restart: unless-stopped
    command: ["serve"]
    expose:
      - "80"
    environment:
      # Public address, for example https://ntfy.example.com
      NTFY_BASE_URL: \${NTFY_URL:-http://localhost}
      NTFY_BEHIND_PROXY: "true"
      NTFY_CACHE_FILE: /var/lib/ntfy/cache.db
      NTFY_AUTH_FILE: /var/lib/ntfy/auth.db
      NTFY_AUTH_DEFAULT_ACCESS: \${NTFY_ACCESS:-read-write}
      NTFY_ATTACHMENT_CACHE_DIR: /var/lib/ntfy/attachments
    volumes:
      - data:/var/lib/ntfy

volumes:
  data:
`,
  },
]
