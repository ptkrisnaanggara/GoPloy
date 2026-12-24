import type { ComposeTemplate } from "../templates"

export const security: ComposeTemplate[] = [
  {
    id: "authentik",
    title: "authentik",
    description: "Single sign-on with OAuth, SAML and LDAP",
    category: "security",
    port: 9000,
    secrets: ["DB_PASSWORD", "AUTHENTIK_SECRET", "ADMIN_PASSWORD"],
    secretLengths: { AUTHENTIK_SECRET: 64 },
    note: "Set AUTHENTIK_URL to the final address. Sign in as akadmin with ADMIN_PASSWORD. The first start takes a few minutes and needs about 2 GB of memory.",
    content: `services:
  authentik:
    image: ghcr.io/goauthentik/server:2026.11
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    command: server
    shm_size: 512mb
    expose:
      - "9000"
    environment:
      AUTHENTIK_SECRET_KEY: \${AUTHENTIK_SECRET:?AUTHENTIK_SECRET is required}
      # Public address, for example https://auth.example.com. It does not start without one.
      AUTHENTIK_WEB__BASE_URL: \${AUTHENTIK_URL:-http://localhost:9000}
      AUTHENTIK_BOOTSTRAP_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      AUTHENTIK_BOOTSTRAP_EMAIL: \${ADMIN_EMAIL:-admin@example.com}
      AUTHENTIK_POSTGRESQL__HOST: db
      AUTHENTIK_POSTGRESQL__NAME: authentik
      AUTHENTIK_POSTGRESQL__USER: authentik
      AUTHENTIK_POSTGRESQL__PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      # The default is IPv6, which fails on a server that has it turned off.
      AUTHENTIK_LISTEN__HTTP: 0.0.0.0:9000
      AUTHENTIK_LISTEN__HTTPS: 0.0.0.0:9443
      AUTHENTIK_LISTEN__METRICS: 0.0.0.0:9300
    volumes:
      - data:/data

  worker:
    image: ghcr.io/goauthentik/server:2026.11
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    command: worker
    shm_size: 512mb
    environment:
      AUTHENTIK_SECRET_KEY: \${AUTHENTIK_SECRET:?AUTHENTIK_SECRET is required}
      # Public address, for example https://auth.example.com. It does not start without one.
      AUTHENTIK_WEB__BASE_URL: \${AUTHENTIK_URL:-http://localhost:9000}
      AUTHENTIK_BOOTSTRAP_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      AUTHENTIK_BOOTSTRAP_EMAIL: \${ADMIN_EMAIL:-admin@example.com}
      AUTHENTIK_POSTGRESQL__HOST: db
      AUTHENTIK_POSTGRESQL__NAME: authentik
      AUTHENTIK_POSTGRESQL__USER: authentik
      AUTHENTIK_POSTGRESQL__PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      # The default is IPv6, which fails on a server that has it turned off.
      AUTHENTIK_LISTEN__HTTP: 0.0.0.0:9000
      AUTHENTIK_LISTEN__HTTPS: 0.0.0.0:9443
      AUTHENTIK_LISTEN__METRICS: 0.0.0.0:9300
    volumes:
      - data:/data

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: authentik
      POSTGRES_USER: authentik
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "authentik", "-d", "authentik"]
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
    id: "keycloak",
    title: "Keycloak",
    description: "Single sign-on and user accounts for your apps",
    category: "security",
    port: 8080,
    secrets: ["DB_PASSWORD", "ADMIN_PASSWORD"],
    note: "Needs a domain with HTTPS. Sign in as admin with ADMIN_PASSWORD, then create a permanent admin account.",
    content: `services:
  keycloak:
    image: quay.io/keycloak/keycloak:26.8
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    command: ["start"]
    expose:
      - "8080"
    environment:
      KC_BOOTSTRAP_ADMIN_USERNAME: \${ADMIN_USER:-admin}
      KC_BOOTSTRAP_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      KC_DB: postgres
      KC_DB_URL: jdbc:postgresql://db:5432/keycloak
      KC_DB_USERNAME: keycloak
      KC_DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      KC_HTTP_ENABLED: "true"
      # Traefik passes on the address and protocol of the visitor.
      KC_PROXY_HEADERS: xforwarded
      KC_HOSTNAME_STRICT: "false"

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: keycloak
      POSTGRES_USER: keycloak
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "keycloak", "-d", "keycloak"]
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
    category: "security",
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
]
