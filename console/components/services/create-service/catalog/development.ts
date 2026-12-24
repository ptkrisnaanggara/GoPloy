import type { ComposeTemplate } from "../templates"

export const development: ComposeTemplate[] = [
  {
    id: "code-server",
    title: "code-server",
    description: "VS Code in the browser",
    category: "development",
    port: 8080,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in with ADMIN_PASSWORD. Use a domain with HTTPS: whoever signs in gets a terminal in this container.",
    content: `services:
  code-server:
    image: codercom/code-server:4.151.0
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - home:/home/coder

volumes:
  home:
`,
  },
  {
    id: "gitea",
    title: "Gitea",
    description: "Lightweight Git server with issues and pull requests",
    category: "development",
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
    id: "glitchtip",
    title: "GlitchTip",
    description: "Error tracking that works with the Sentry SDKs",
    category: "development",
    port: 8000,
    secrets: ["DB_PASSWORD", "GLITCHTIP_SECRET"],
    note: "Set GLITCHTIP_URL to the final address. Create your account right after the deploy, then set GLITCHTIP_ALLOW_SIGNUP=false.",
    content: `services:
  glitchtip:
    image: glitchtip/glitchtip:7.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "8000"
    environment:
      DATABASE_URL: postgresql://glitchtip:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/glitchtip
      VALKEY_URL: redis://redis:6379/0
      SECRET_KEY: \${GLITCHTIP_SECRET:?GLITCHTIP_SECRET is required}
      PORT: "8000"
      # Public address, for example https://errors.example.com
      GLITCHTIP_DOMAIN: \${GLITCHTIP_URL:-http://localhost:8000}
      ENABLE_USER_REGISTRATION: \${GLITCHTIP_ALLOW_SIGNUP:-true}
      # Set to smtp://user:password@host:587 to send email.
      EMAIL_URL: \${EMAIL_URL:-consolemail://}
    volumes:
      - uploads:/code/uploads

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: glitchtip
      POSTGRES_USER: glitchtip
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "glitchtip", "-d", "glitchtip"]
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
  uploads:
  db:
  redis:
`,
  },
  {
    id: "jenkins",
    title: "Jenkins",
    description: "Automation server for builds and deployments",
    category: "development",
    port: 8080,
    secrets: [],
    note: "Open the site right after the deploy. It asks for a password that appears once, in the runtime logs of the first start.",
    content: `services:
  jenkins:
    image: jenkins/jenkins:lts
    restart: unless-stopped
    expose:
      - "8080"
    volumes:
      - home:/var/jenkins_home

volumes:
  home:
`,
  },
  {
    id: "meilisearch",
    title: "Meilisearch",
    description: "Fast search engine for your apps",
    category: "development",
    port: 7700,
    secrets: ["MEILI_MASTER_KEY"],
    note: "This is an API: send MEILI_MASTER_KEY as a bearer token. In production mode it has no web page.",
    content: `services:
  meilisearch:
    image: getmeili/meilisearch:v1.60
    restart: unless-stopped
    expose:
      - "7700"
    environment:
      MEILI_ENV: production
      MEILI_MASTER_KEY: \${MEILI_MASTER_KEY:?MEILI_MASTER_KEY is required}
      MEILI_NO_ANALYTICS: "true"
    volumes:
      - data:/meili_data

volumes:
  data:
`,
  },
  {
    id: "opengist",
    title: "Opengist",
    description: "Share code snippets, stored in Git",
    category: "development",
    port: 6157,
    secrets: [],
    note: "Open the site right after the deploy: the first account registered is the admin. Then turn off sign-up in the admin panel.",
    content: `services:
  opengist:
    image: ghcr.io/thomiceli/opengist:1.16
    restart: unless-stopped
    expose:
      - "6157"
    environment:
      # Public address, for example https://gist.example.com
      OG_EXTERNAL_URL: \${OPENGIST_URL:-}
      OG_SSH_GIT_ENABLED: "false"
    volumes:
      - data:/opengist

volumes:
  data:
`,
  },
  {
    id: "penpot",
    title: "Penpot",
    description: "Design and prototype interfaces, like Figma",
    category: "development",
    port: 8080,
    secrets: ["DB_PASSWORD", "PENPOT_SECRET"],
    note: "Set PENPOT_URL to the final address, because the page calls it. Create your account right after the deploy, then set PENPOT_REGISTRATION=disable-registration.",
    content: `services:
  penpot:
    image: penpotapp/frontend:2.20
    restart: unless-stopped
    depends_on:
      backend:
        condition: service_started
      exporter:
        condition: service_started
    expose:
      - "8080"
    environment:
      PENPOT_FLAGS: &flags disable-admin-console disable-email-verification enable-login-with-password disable-secure-session-cookies \${PENPOT_REGISTRATION:-enable-registration}
      # Public address, for example https://design.example.com
      PENPOT_PUBLIC_URI: &url \${PENPOT_URL:-http://localhost:8080}
      PENPOT_BACKEND_URI: http://backend:6060
      PENPOT_EXPORTER_URI: http://exporter:6061
      # Listening on IPv6 fails on a server that has it turned off.
      PENPOT_DISABLE_IPV6_LISTEN: "true"
    volumes:
      - assets:/opt/data/assets

  backend:
    image: penpotapp/backend:2.20
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    environment:
      PENPOT_FLAGS: *flags
      PENPOT_PUBLIC_URI: *url
      PENPOT_SECRET_KEY: \${PENPOT_SECRET:?PENPOT_SECRET is required}
      PENPOT_DATABASE_URI: postgresql://db/penpot
      PENPOT_DATABASE_USERNAME: penpot
      PENPOT_DATABASE_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      PENPOT_REDIS_URI: redis://redis/0
      PENPOT_OBJECTS_STORAGE_BACKEND: fs
      PENPOT_OBJECTS_STORAGE_FS_DIRECTORY: /opt/data/assets
      PENPOT_TELEMETRY_ENABLED: "false"
    volumes:
      - assets:/opt/data/assets

  exporter:
    image: penpotapp/exporter:2.20
    restart: unless-stopped
    depends_on:
      redis:
        condition: service_healthy
    environment:
      # Opens the design on the internal network to export it.
      PENPOT_PUBLIC_URI: http://penpot:8080
      PENPOT_SECRET_KEY: \${PENPOT_SECRET:?PENPOT_SECRET is required}
      PENPOT_REDIS_URI: redis://redis/0

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: penpot
      POSTGRES_USER: penpot
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "penpot", "-d", "penpot"]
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
  assets:
  db:
  redis:
`,
  },
  {
    id: "unleash",
    title: "Unleash",
    description: "Feature flags for your apps",
    category: "development",
    port: 4242,
    secrets: ["DB_PASSWORD", "ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  unleash:
    image: unleashorg/unleash-server:8.4
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "4242"
    environment:
      DATABASE_URL: postgresql://unleash:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/unleash
      DATABASE_SSL: "false"
      UNLEASH_DEFAULT_ADMIN_USERNAME: \${ADMIN_USER:-admin}
      UNLEASH_DEFAULT_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, for example https://flags.example.com
      UNLEASH_URL: \${UNLEASH_URL:-http://localhost:4242}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: unleash
      POSTGRES_USER: unleash
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "unleash", "-d", "unleash"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
  {
    id: "verdaccio",
    title: "Verdaccio",
    description: "Private npm registry",
    category: "development",
    port: 4873,
    secrets: [],
    note: "Anyone with the address can register with npm adduser and publish. Edit the config file in the conf volume to restrict that.",
    content: `services:
  verdaccio:
    image: verdaccio/verdaccio:7.2
    restart: unless-stopped
    expose:
      - "4873"
    environment:
      # Public address, for example https://npm.example.com
      VERDACCIO_PUBLIC_URL: \${VERDACCIO_URL:-}
    volumes:
      - storage:/verdaccio/storage
      - conf:/verdaccio/conf
      - plugins:/verdaccio/plugins

volumes:
  storage:
  conf:
  plugins:
`,
  },
]
