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
