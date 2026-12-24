import type { ComposeTemplate } from "../templates"

export const projects: ComposeTemplate[] = [
  {
    id: "kanboard",
    title: "Kanboard",
    description: "Simple Kanban boards",
    category: "projects",
    port: 80,
    secrets: [],
    note: "Sign in as admin with the password admin, and change that password right away.",
    content: `services:
  kanboard:
    image: kanboard/kanboard:v1.2.60
    restart: unless-stopped
    expose:
      - "80"
    volumes:
      - data:/var/www/app/data
      - plugins:/var/www/app/plugins

volumes:
  data:
  plugins:
`,
  },
  {
    id: "leantime",
    title: "Leantime",
    description: "Project management for people who are not project managers",
    category: "projects",
    port: 8080,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "LEANTIME_SECRET"],
    note: "Open the site right after the deploy: the first visitor runs the setup and creates the admin account.",
    content: `services:
  leantime:
    image: leantime/leantime:3.18.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      # Public address, for example https://projects.example.com
      LEAN_APP_URL: \${LEANTIME_URL:-}
      LEAN_SESSION_PASSWORD: \${LEANTIME_SECRET:?LEANTIME_SECRET is required}
      LEAN_DB_HOST: db
      LEAN_DB_USER: leantime
      LEAN_DB_DATABASE: leantime
      LEAN_DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - userfiles:/var/www/html/userfiles
      - public:/var/www/html/public/userfiles
      - plugins:/var/www/html/app/Plugins
      - logs:/var/www/html/storage/logs

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: leantime
      MARIADB_USER: leantime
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
  userfiles:
  public:
  plugins:
  logs:
  db:
`,
  },
  {
    id: "mattermost",
    title: "Mattermost",
    description: "Team chat, an alternative to Slack",
    category: "projects",
    port: 8065,
    secrets: ["DB_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor creates the admin account. Set MATTERMOST_URL to the final address.",
    content: `services:
  mattermost:
    image: mattermost/mattermost-team-edition:12.2
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8065"
    environment:
      MM_SQLSETTINGS_DRIVERNAME: postgres
      MM_SQLSETTINGS_DATASOURCE: postgres://mattermost:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/mattermost?sslmode=disable
      # Public address, for example https://chat.example.com
      MM_SERVICESETTINGS_SITEURL: \${MATTERMOST_URL:-}
      MM_SERVICESETTINGS_LISTENADDRESS: 0.0.0.0:8065
    volumes:
      - config:/mattermost/config
      - data:/mattermost/data
      - logs:/mattermost/logs
      - plugins:/mattermost/plugins
      - client-plugins:/mattermost/client/plugins

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: mattermost
      POSTGRES_USER: mattermost
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "mattermost", "-d", "mattermost"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  config:
  data:
  logs:
  plugins:
  client-plugins:
  db:
`,
  },
  {
    id: "planka",
    title: "PLANKA",
    description: "Kanban boards with real-time updates, like Trello",
    category: "projects",
    port: 1337,
    secrets: ["DB_PASSWORD", "PLANKA_SECRET", "ADMIN_PASSWORD"],
    note: "Set PLANKA_URL to the final address, or signing in fails. Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  planka:
    image: ghcr.io/plankanban/planka:2.3.1
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "1337"
    environment:
      # Public address, for example https://boards.example.com
      BASE_URL: \${PLANKA_URL:-http://localhost:1337}
      DATABASE_URL: postgresql://planka:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/planka
      SECRET_KEY: \${PLANKA_SECRET:?PLANKA_SECRET is required}
      TRUST_PROXY: "true"
      DEFAULT_ADMIN_EMAIL: \${ADMIN_EMAIL:-admin@example.com}
      DEFAULT_ADMIN_USERNAME: \${ADMIN_USER:-admin}
      DEFAULT_ADMIN_NAME: Admin
      DEFAULT_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - data:/app/data

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: planka
      POSTGRES_USER: planka
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "planka", "-d", "planka"]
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
    id: "vikunja",
    title: "Vikunja",
    description: "To-do lists, boards and plans for a team",
    category: "projects",
    port: 3456,
    secrets: ["VIKUNJA_SECRET"],
    note: "Create your account right after the deploy, then set VIKUNJA_ALLOW_SIGNUP=false.",
    content: `services:
  vikunja:
    image: vikunja/vikunja:2.9
    restart: unless-stopped
    # New volumes belong to root, and the default user could not write to them.
    user: "0:0"
    expose:
      - "3456"
    environment:
      VIKUNJA_SERVICE_SECRET: \${VIKUNJA_SECRET:?VIKUNJA_SECRET is required}
      # Public address, for example https://tasks.example.com
      VIKUNJA_SERVICE_PUBLICURL: \${VIKUNJA_URL:-http://localhost:3456}
      VIKUNJA_SERVICE_ENABLEREGISTRATION: \${VIKUNJA_ALLOW_SIGNUP:-true}
      VIKUNJA_DATABASE_PATH: /db/vikunja.db
    volumes:
      - files:/app/vikunja/files
      - db:/db

volumes:
  files:
  db:
`,
  },
]
