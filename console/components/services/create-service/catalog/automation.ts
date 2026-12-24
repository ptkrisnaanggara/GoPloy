import type { ComposeTemplate } from "../templates"

export const automation: ComposeTemplate[] = [
  {
    id: "activepieces",
    title: "Activepieces",
    description: "Automation between apps, an alternative to Zapier",
    category: "automation",
    port: 80,
    secrets: ["DB_PASSWORD", "ACTIVEPIECES_ENCRYPTION_KEY", "ACTIVEPIECES_JWT_SECRET"],
    secretLengths: { ACTIVEPIECES_ENCRYPTION_KEY: 32 },
    note: "Open the site right after the deploy: the first visitor creates the admin account. Set ACTIVEPIECES_URL to the final address, because webhooks use it.",
    content: `services:
  activepieces:
    image: activepieces/activepieces:0.95.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "80"
    environment:
      AP_ENVIRONMENT: prod
      AP_EXECUTION_MODE: UNSANDBOXED
      AP_TELEMETRY_ENABLED: "false"
      AP_ENCRYPTION_KEY: \${ACTIVEPIECES_ENCRYPTION_KEY:?ACTIVEPIECES_ENCRYPTION_KEY is required}
      AP_JWT_SECRET: \${ACTIVEPIECES_JWT_SECRET:?ACTIVEPIECES_JWT_SECRET is required}
      # Public address, for example https://flows.example.com
      AP_FRONTEND_URL: \${ACTIVEPIECES_URL:-http://localhost}
      AP_POSTGRES_HOST: db
      AP_POSTGRES_PORT: "5432"
      AP_POSTGRES_DATABASE: activepieces
      AP_POSTGRES_USERNAME: activepieces
      AP_POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      AP_REDIS_HOST: redis
      AP_REDIS_PORT: "6379"
    volumes:
      - cache:/usr/src/app/cache

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: activepieces
      POSTGRES_USER: activepieces
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "activepieces", "-d", "activepieces"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

  redis:
    image: redis:8-alpine
    restart: unless-stopped
    volumes:
      - redis:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  cache:
  db:
  redis:
`,
  },
  {
    id: "evolution-api",
    title: "Evolution API",
    description: "WhatsApp API for bots and integrations",
    category: "automation",
    port: 8080,
    secrets: ["DB_PASSWORD", "EVOLUTION_API_KEY"],
    note: "Open /manager and sign in with EVOLUTION_API_KEY. It uses the unofficial WhatsApp Web protocol, so WhatsApp may block a number that sends bulk messages.",
    content: `services:
  evolution-api:
    image: evoapicloud/evolution-api:v2.3.8
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      # Public address, for example https://wa.example.com
      SERVER_URL: \${EVOLUTION_URL:-http://localhost:8080}
      AUTHENTICATION_API_KEY: \${EVOLUTION_API_KEY:?EVOLUTION_API_KEY is required}
      DATABASE_ENABLED: "true"
      DATABASE_PROVIDER: postgresql
      DATABASE_CONNECTION_URI: postgresql://evolution:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/evolution
      CACHE_REDIS_ENABLED: "true"
      CACHE_REDIS_URI: redis://redis:6379
      CACHE_REDIS_PREFIX_KEY: evolution
      CACHE_REDIS_SAVE_INSTANCES: "true"
      CACHE_LOCAL_ENABLED: "false"
      TELEMETRY: "false"
    volumes:
      - instances:/evolution/instances

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: evolution
      POSTGRES_USER: evolution
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "evolution", "-d", "evolution"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

  redis:
    image: redis:8-alpine
    restart: unless-stopped
    volumes:
      - redis:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  instances:
  db:
  redis:
`,
  },
  {
    id: "n8n",
    title: "n8n",
    description: "Workflow automation that connects apps and APIs",
    category: "automation",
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
]
