import type { ComposeTemplate } from "../templates"

export const knowledge: ComposeTemplate[] = [
  {
    id: "bookstack",
    title: "BookStack",
    description: "Documentation in books, chapters and pages",
    category: "knowledge",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "BOOKSTACK_KEY"],
    secretLengths: { BOOKSTACK_KEY: 32 },
    note: "Set BOOKSTACK_URL to the final address first, because every link uses it. Sign in as admin@admin.com with the password \"password\", and change both right away.",
    content: `services:
  bookstack:
    image: lscr.io/linuxserver/bookstack:26.12.1
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      # Public address, for example https://wiki.example.com
      APP_URL: \${BOOKSTACK_URL:-http://localhost}
      APP_KEY: \${BOOKSTACK_KEY:?BOOKSTACK_KEY is required}
      DB_HOST: db
      DB_PORT: "3306"
      DB_DATABASE: bookstack
      DB_USERNAME: bookstack
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - config:/config

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: bookstack
      MARIADB_USER: bookstack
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
  config:
  db:
`,
  },
  {
    id: "docmost",
    title: "Docmost",
    description: "Team wiki with real-time editing, like Notion",
    category: "knowledge",
    port: 3000,
    secrets: ["DB_PASSWORD", "DOCMOST_SECRET"],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  docmost:
    image: docmost/docmost:0.98
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      # Public address, for example https://docs.example.com
      APP_URL: \${DOCMOST_URL:-http://localhost:3000}
      APP_SECRET: \${DOCMOST_SECRET:?DOCMOST_SECRET is required}
      DATABASE_URL: postgresql://docmost:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/docmost
      REDIS_URL: redis://redis:6379
    volumes:
      - storage:/app/data/storage

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: docmost
      POSTGRES_USER: docmost
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "docmost", "-d", "docmost"]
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
  storage:
  db:
  redis:
`,
  },
  {
    id: "freshrss",
    title: "FreshRSS",
    description: "RSS reader for the web and mobile apps",
    category: "knowledge",
    port: 80,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor runs the setup and creates the admin account. SQLite is fine as the database.",
    content: `services:
  freshrss:
    image: freshrss/freshrss:1.31.0
    restart: unless-stopped
    expose:
      - "80"
    environment:
      CRON_MIN: "3,33"
      TZ: \${TZ:-UTC}
    volumes:
      - data:/var/www/FreshRSS/data
      - extensions:/var/www/FreshRSS/extensions

volumes:
  data:
  extensions:
`,
  },
  {
    id: "karakeep",
    title: "Karakeep",
    description: "Save links, notes and images, with full-text search",
    category: "knowledge",
    port: 3000,
    secrets: ["KARAKEEP_SECRET", "MEILI_MASTER_KEY"],
    note: "Set KARAKEEP_URL to the final address. Create your account right after the deploy, then set KARAKEEP_DISABLE_SIGNUP=true.",
    content: `services:
  karakeep:
    image: ghcr.io/karakeep-app/karakeep:0.36.0
    restart: unless-stopped
    depends_on:
      meilisearch:
        condition: service_started
    expose:
      - "3000"
    environment:
      DATA_DIR: /data
      NEXTAUTH_SECRET: \${KARAKEEP_SECRET:?KARAKEEP_SECRET is required}
      # Public address, for example https://links.example.com
      NEXTAUTH_URL: \${KARAKEEP_URL:-http://localhost:3000}
      DISABLE_SIGNUPS: \${KARAKEEP_DISABLE_SIGNUP:-false}
      MEILI_ADDR: http://meilisearch:7700
      MEILI_MASTER_KEY: \${MEILI_MASTER_KEY:?MEILI_MASTER_KEY is required}
      # Optional: tags and summaries by AI.
      OPENAI_API_KEY: \${OPENAI_API_KEY:-}
    volumes:
      - data:/data

  meilisearch:
    image: getmeili/meilisearch:v1.60
    restart: unless-stopped
    environment:
      MEILI_ENV: production
      MEILI_MASTER_KEY: \${MEILI_MASTER_KEY:?MEILI_MASTER_KEY is required}
      MEILI_NO_ANALYTICS: "true"
    volumes:
      - search:/meili_data

volumes:
  data:
  search:
`,
  },
  {
    id: "linkding",
    title: "linkding",
    description: "Fast and simple bookmark manager",
    category: "knowledge",
    port: 9090,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  linkding:
    image: sissbruecker/linkding:1.47.0
    restart: unless-stopped
    expose:
      - "9090"
    environment:
      # The image listens on IPv6, which fails on a server that has it turned off.
      LD_SERVER_HOST: 0.0.0.0
      LD_SUPERUSER_NAME: \${ADMIN_USER:-admin}
      LD_SUPERUSER_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, needed once the site uses HTTPS, for example https://links.example.com
      LD_CSRF_TRUSTED_ORIGINS: \${LINKDING_URL:-http://localhost}
    volumes:
      - data:/etc/linkding/data

volumes:
  data:
`,
  },
  {
    id: "linkwarden",
    title: "Linkwarden",
    description: "Save, organize and archive web pages",
    category: "knowledge",
    port: 3000,
    secrets: ["DB_PASSWORD", "LINKWARDEN_SECRET"],
    note: "Set LINKWARDEN_URL to the final address, because sign-in uses it. Create your account right after the deploy, then set LINKWARDEN_DISABLE_SIGNUP=true.",
    content: `services:
  linkwarden:
    image: ghcr.io/linkwarden/linkwarden:v2.18.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      DATABASE_URL: postgresql://linkwarden:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/linkwarden
      NEXTAUTH_SECRET: \${LINKWARDEN_SECRET:?LINKWARDEN_SECRET is required}
      # Public address followed by /api/v1/auth, for example https://links.example.com/api/v1/auth
      NEXTAUTH_URL: \${LINKWARDEN_URL:-http://localhost:3000}/api/v1/auth
      NEXT_PUBLIC_DISABLE_REGISTRATION: \${LINKWARDEN_DISABLE_SIGNUP:-false}
    volumes:
      - data:/data/data

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: linkwarden
      POSTGRES_USER: linkwarden
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "linkwarden", "-d", "linkwarden"]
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
    id: "memos",
    title: "Memos",
    description: "Quick notes in a private timeline",
    category: "knowledge",
    port: 5230,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  memos:
    image: neosmemo/memos:26.11
    restart: unless-stopped
    expose:
      - "5230"
    volumes:
      - data:/var/opt/memos

volumes:
  data:
`,
  },
  {
    id: "miniflux",
    title: "Miniflux",
    description: "Minimal RSS reader",
    category: "knowledge",
    port: 8080,
    secrets: ["DB_PASSWORD", "ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  miniflux:
    image: miniflux/miniflux:2.3.6
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      DATABASE_URL: postgresql://miniflux:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/miniflux?sslmode=disable
      RUN_MIGRATIONS: "1"
      CREATE_ADMIN: "1"
      ADMIN_USERNAME: \${ADMIN_USER:-admin}
      ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, for example https://rss.example.com
      BASE_URL: \${MINIFLUX_URL:-http://localhost:8080}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: miniflux
      POSTGRES_USER: miniflux
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "miniflux", "-d", "miniflux"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
  {
    id: "paperless-ngx",
    title: "Paperless-ngx",
    description: "Scan, search and archive paper documents",
    category: "knowledge",
    port: 8000,
    secrets: ["DB_PASSWORD", "PAPERLESS_SECRET", "ADMIN_PASSWORD"],
    note: "Set PAPERLESS_PUBLIC_URL to the final address. Sign in as admin with ADMIN_PASSWORD. The first start takes a few minutes.",
    content: `services:
  paperless-ngx:
    image: ghcr.io/paperless-ngx/paperless-ngx:3.6
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "8000"
    environment:
      PAPERLESS_REDIS: redis://redis:6379
      PAPERLESS_DBENGINE: postgresql
      PAPERLESS_DBHOST: db
      PAPERLESS_DBNAME: paperlessngx
      PAPERLESS_DBUSER: paperlessngx
      PAPERLESS_DBPASS: \${DB_PASSWORD:?DB_PASSWORD is required}
      PAPERLESS_SECRET_KEY: \${PAPERLESS_SECRET:?PAPERLESS_SECRET is required}
      PAPERLESS_ADMIN_USER: \${ADMIN_USER:-admin}
      PAPERLESS_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, for example https://paper.example.com
      PAPERLESS_URL: \${PAPERLESS_PUBLIC_URL:-http://localhost:8000}
      # The image listens on IPv6, which fails on a server that has it turned off.
      PAPERLESS_BIND_ADDR: 0.0.0.0
      PAPERLESS_TIME_ZONE: \${TZ:-UTC}
      # Languages of your documents, for example ind+eng
      PAPERLESS_OCR_LANGUAGE: \${OCR_LANGUAGE:-eng}
      PAPERLESS_OCR_LANGUAGES: \${OCR_INSTALL:-ind}
    volumes:
      - data:/usr/src/paperless/data
      - media:/usr/src/paperless/media
      - consume:/usr/src/paperless/consume

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: paperlessngx
      POSTGRES_USER: paperlessngx
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "paperlessngx", "-d", "paperlessngx"]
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
  data:
  media:
  consume:
  db:
  redis:
`,
  },
  {
    id: "trilium",
    title: "Trilium",
    description: "Notes in a tree, for a personal knowledge base",
    category: "knowledge",
    port: 8080,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor chooses the password.",
    content: `services:
  trilium:
    image: triliumnext/trilium:v0.108.1
    restart: unless-stopped
    expose:
      - "8080"
    volumes:
      - data:/home/node/trilium-data

volumes:
  data:
`,
  },
  {
    id: "wallabag",
    title: "wallabag",
    description: "Save articles to read later",
    category: "knowledge",
    port: 80,
    secrets: ["WALLABAG_SECRET"],
    note: "Set WALLABAG_URL to the final address first, because every link uses it. Sign in as wallabag with the password wallabag, and change that password right away.",
    content: `services:
  wallabag:
    image: wallabag/wallabag:2.6.19
    restart: unless-stopped
    expose:
      - "80"
    environment:
      SYMFONY__ENV__SECRET: \${WALLABAG_SECRET:?WALLABAG_SECRET is required}
      # Public address without a trailing slash, for example https://read.example.com
      SYMFONY__ENV__DOMAIN_NAME: \${WALLABAG_URL:-http://localhost}
    volumes:
      - data:/var/www/wallabag/data
      - images:/var/www/wallabag/web/assets/images

volumes:
  data:
  images:
`,
  },
  {
    id: "wikijs",
    title: "Wiki.js",
    description: "Wiki with Markdown and visual editors",
    category: "knowledge",
    port: 3000,
    secrets: ["DB_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  wikijs:
    image: ghcr.io/requarks/wiki:2
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "3000"
    environment:
      DB_TYPE: postgres
      DB_HOST: db
      DB_PORT: "5432"
      DB_NAME: wikijs
      DB_USER: wikijs
      DB_PASS: \${DB_PASSWORD:?DB_PASSWORD is required}

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: wikijs
      POSTGRES_USER: wikijs
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "wikijs", "-d", "wikijs"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  db:
`,
  },
]
