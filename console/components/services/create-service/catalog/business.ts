import type { ComposeTemplate } from "../templates"

export const business: ComposeTemplate[] = [
  {
    id: "baserow",
    title: "Baserow",
    description: "Online database, an alternative to Airtable",
    category: "business",
    port: 80,
    secrets: [],
    note: "Set BASEROW_URL to the final address, because the page calls it. Then open the site right away: the first visitor creates the admin account. The image is large and needs about 2 GB of memory.",
    content: `services:
  baserow:
    image: baserow/baserow:3.0.2
    restart: unless-stopped
    expose:
      - "80"
    environment:
      # Public address, for example https://tables.example.com
      BASEROW_PUBLIC_URL: \${BASEROW_URL:-http://localhost}
    volumes:
      - data:/baserow/data

volumes:
  data:
`,
  },
  {
    id: "chatwoot",
    title: "Chatwoot",
    description: "Live chat, WhatsApp and email support in one inbox",
    category: "business",
    port: 3000,
    secrets: ["DB_PASSWORD", "CHATWOOT_SECRET"],
    note: "Set CHATWOOT_URL to the final address. Then open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  chatwoot:
    image: chatwoot/chatwoot:v4.21.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    entrypoint: docker/entrypoints/rails.sh
    command: ["sh", "-c", "bundle exec rails db:chatwoot_prepare && exec bundle exec rails s -p 3000 -b 0.0.0.0"]
    expose:
      - "3000"
    environment:
      SECRET_KEY_BASE: \${CHATWOOT_SECRET:?CHATWOOT_SECRET is required}
      # Public address, for example https://chat.example.com
      FRONTEND_URL: \${CHATWOOT_URL:-http://localhost:3000}
      RAILS_ENV: production
      NODE_ENV: production
      INSTALLATION_ENV: docker
      RAILS_LOG_TO_STDOUT: "true"
      ENABLE_ACCOUNT_SIGNUP: \${CHATWOOT_ALLOW_SIGNUP:-false}
      POSTGRES_HOST: db
      POSTGRES_DATABASE: chatwoot
      POSTGRES_USERNAME: chatwoot
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      REDIS_URL: redis://redis:6379
      ACTIVE_STORAGE_SERVICE: local
    volumes:
      - storage:/app/storage

  worker:
    image: chatwoot/chatwoot:v4.21.0
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
      chatwoot:
        condition: service_started
    command: ["bundle", "exec", "sidekiq", "-C", "config/sidekiq.yml"]
    environment:
      SECRET_KEY_BASE: \${CHATWOOT_SECRET:?CHATWOOT_SECRET is required}
      # Public address, for example https://chat.example.com
      FRONTEND_URL: \${CHATWOOT_URL:-http://localhost:3000}
      RAILS_ENV: production
      NODE_ENV: production
      INSTALLATION_ENV: docker
      RAILS_LOG_TO_STDOUT: "true"
      ENABLE_ACCOUNT_SIGNUP: \${CHATWOOT_ALLOW_SIGNUP:-false}
      POSTGRES_HOST: db
      POSTGRES_DATABASE: chatwoot
      POSTGRES_USERNAME: chatwoot
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      REDIS_URL: redis://redis:6379
      ACTIVE_STORAGE_SERVICE: local
    volumes:
      - storage:/app/storage

  db:
    image: pgvector/pgvector:pg17
    restart: unless-stopped
    environment:
      POSTGRES_DB: chatwoot
      POSTGRES_USER: chatwoot
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "chatwoot", "-d", "chatwoot"]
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
    id: "docuseal",
    title: "DocuSeal",
    description: "Fill in and sign documents online",
    category: "business",
    port: 3000,
    secrets: ["DOCUSEAL_SECRET"],
    secretLengths: { DOCUSEAL_SECRET: 64 },
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  docuseal:
    image: docuseal/docuseal:3.4.4
    restart: unless-stopped
    expose:
      - "3000"
    environment:
      SECRET_KEY_BASE: \${DOCUSEAL_SECRET:?DOCUSEAL_SECRET is required}
    volumes:
      - data:/data

volumes:
  data:
`,
  },
  {
    id: "dolibarr",
    title: "Dolibarr",
    description: "ERP and CRM for small companies",
    category: "business",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "ADMIN_PASSWORD", "DOLIBARR_KEY"],
    note: "Sign in as admin with ADMIN_PASSWORD. The first start takes a few minutes.",
    content: `services:
  dolibarr:
    image: dolibarr/dolibarr:24
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      DOLI_DB_HOST: db
      DOLI_DB_NAME: dolibarr
      DOLI_DB_USER: dolibarr
      DOLI_DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      DOLI_ADMIN_LOGIN: \${ADMIN_USER:-admin}
      DOLI_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      DOLI_INSTANCE_UNIQUE_ID: \${DOLIBARR_KEY:?DOLIBARR_KEY is required}
      # Public address, for example https://erp.example.com
      DOLI_URL_ROOT: \${DOLIBARR_URL:-http://localhost}
    volumes:
      - documents:/var/www/documents
      - custom:/var/www/html/custom

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: dolibarr
      MARIADB_USER: dolibarr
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
  documents:
  custom:
  db:
`,
  },
  {
    id: "espocrm",
    title: "EspoCRM",
    description: "Customers, sales and support in one CRM",
    category: "business",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "ADMIN_PASSWORD"],
    note: "Set ESPOCRM_URL to the final address. Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  espocrm:
    image: espocrm/espocrm:10
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      ESPOCRM_DATABASE_HOST: db
      ESPOCRM_DATABASE_NAME: espocrm
      ESPOCRM_DATABASE_USER: espocrm
      ESPOCRM_DATABASE_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      ESPOCRM_ADMIN_USERNAME: \${ADMIN_USER:-admin}
      ESPOCRM_ADMIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Public address, for example https://crm.example.com
      ESPOCRM_SITE_URL: \${ESPOCRM_URL:-http://localhost}
    volumes:
      - data:/var/www/html/data
      - custom:/var/www/html/custom
      - client:/var/www/html/client/custom

  daemon:
    image: espocrm/espocrm:10
    restart: unless-stopped
    depends_on:
      espocrm:
        condition: service_started
    # Runs scheduled jobs, such as reading and sending email.
    entrypoint: docker-daemon.sh
    volumes:
      - data:/var/www/html/data
      - custom:/var/www/html/custom
      - client:/var/www/html/client/custom

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: espocrm
      MARIADB_USER: espocrm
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
  custom:
  client:
  db:
`,
  },
  {
    id: "kimai",
    title: "Kimai",
    description: "Time tracking with invoices and reports",
    category: "business",
    port: 8001,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "KIMAI_SECRET", "ADMIN_PASSWORD"],
    note: "Sign in as admin@example.com with ADMIN_PASSWORD. Set ADMIN_EMAIL before the first deploy to use your own address.",
    content: `services:
  kimai:
    image: kimai/kimai2:apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8001"
    environment:
      DATABASE_URL: mysql://kimai:\${DB_PASSWORD:?DB_PASSWORD is required}@db/kimai?charset=utf8mb4&serverVersion=11.8.0-MariaDB
      APP_SECRET: \${KIMAI_SECRET:?KIMAI_SECRET is required}
      ADMINMAIL: \${ADMIN_EMAIL:-admin@example.com}
      ADMINPASS: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # Traefik, which says whether the visitor used HTTPS.
      TRUSTED_PROXIES: 10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
    volumes:
      - data:/opt/kimai/var/data
      - plugins:/opt/kimai/var/plugins

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: kimai
      MARIADB_USER: kimai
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
  plugins:
  db:
`,
  },
  {
    id: "listmonk",
    title: "listmonk",
    description: "Newsletters and mailing lists",
    category: "business",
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
    id: "nocobase",
    title: "NocoBase",
    description: "Build internal tools without code",
    category: "business",
    port: 80,
    secrets: ["DB_PASSWORD", "NOCOBASE_KEY"],
    note: "Sign in as admin@nocobase.com with the password admin123, and change both right away. The first start takes a few minutes.",
    content: `services:
  nocobase:
    image: nocobase/nocobase:2.2.64
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      APP_KEY: \${NOCOBASE_KEY:?NOCOBASE_KEY is required}
      DB_DIALECT: postgres
      DB_HOST: db
      DB_PORT: "5432"
      DB_DATABASE: nocobase
      DB_USER: nocobase
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      TZ: \${TZ:-UTC}
    volumes:
      - storage:/app/nocobase/storage

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: nocobase
      POSTGRES_USER: nocobase
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "nocobase", "-d", "nocobase"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  storage:
  db:
`,
  },
  {
    id: "nocodb",
    title: "NocoDB",
    description: "Spreadsheet interface on a real database",
    category: "business",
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
    id: "odoo",
    title: "Odoo",
    description: "ERP: sales, stock, invoices, accounting and more",
    category: "business",
    port: 8069,
    secrets: ["DB_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor creates the database and the admin account. Replace the master password shown there with a strong one and keep it.",
    content: `services:
  odoo:
    image: odoo:19
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    command: ["odoo", "--proxy-mode"]
    expose:
      - "8069"
    environment:
      HOST: db
      USER: odoo
      PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - data:/var/lib/odoo
      - config:/etc/odoo
      - addons:/mnt/extra-addons

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      # Odoo creates its own database next to this one.
      POSTGRES_DB: postgres
      POSTGRES_USER: odoo
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "odoo", "-d", "postgres"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  data:
  config:
  addons:
  db:
`,
  },
  {
    id: "snipe-it",
    title: "Snipe-IT",
    description: "Track laptops, licenses and other company assets",
    category: "business",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "SNIPEIT_KEY"],
    secretLengths: { SNIPEIT_KEY: 32 },
    note: "Set SNIPEIT_URL to the final address first. Then open the site right after the deploy: the first visitor runs the setup and creates the admin account.",
    content: `services:
  snipe-it:
    image: snipe/snipe-it:v8.8.7
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      APP_ENV: production
      APP_DEBUG: "false"
      APP_KEY: \${SNIPEIT_KEY:?SNIPEIT_KEY is required}
      # Public address, for example https://assets.example.com
      APP_URL: \${SNIPEIT_URL:-http://localhost}
      APP_TIMEZONE: \${TZ:-UTC}
      APP_LOCALE: \${SNIPEIT_LOCALE:-en-US}
      APP_TRUSTED_PROXIES: 10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
      DB_CONNECTION: mysql
      DB_HOST: db
      DB_PORT: "3306"
      DB_DATABASE: snipeit
      DB_USERNAME: snipeit
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - data:/var/lib/snipeit

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: snipeit
      MARIADB_USER: snipeit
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
    id: "twenty",
    title: "Twenty",
    description: "Modern CRM, an alternative to Salesforce",
    category: "business",
    port: 3000,
    secrets: ["DB_PASSWORD", "TWENTY_SECRET"],
    note: "Set TWENTY_URL to the final address, because the page calls it. Then open the site right away: the first visitor creates the workspace.",
    content: `services:
  twenty:
    image: twentycrm/twenty:v2.75
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    # New volumes belong to root, and the default user could not write to them.
    user: "0:0"
    expose:
      - "3000"
    environment:
      # Public address, for example https://crm.example.com
      SERVER_URL: \${TWENTY_URL:-http://localhost:3000}
      PG_DATABASE_URL: postgres://twenty:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/twenty
      REDIS_URL: redis://redis:6379
      STORAGE_TYPE: local
      APP_SECRET: \${TWENTY_SECRET:?TWENTY_SECRET is required}
    volumes:
      - storage:/app/packages/twenty-server/.local-storage

  worker:
    image: twentycrm/twenty:v2.75
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
      twenty:
        condition: service_started
    command: ["yarn", "worker:prod"]
    user: "0:0"
    environment:
      SERVER_URL: \${TWENTY_URL:-http://localhost:3000}
      PG_DATABASE_URL: postgres://twenty:\${DB_PASSWORD:?DB_PASSWORD is required}@db:5432/twenty
      REDIS_URL: redis://redis:6379
      STORAGE_TYPE: local
      APP_SECRET: \${TWENTY_SECRET:?TWENTY_SECRET is required}
      # The web container migrates the database.
      DISABLE_DB_MIGRATIONS: "true"
      DISABLE_CRON_JOBS_REGISTRATION: "true"
    volumes:
      - storage:/app/packages/twenty-server/.local-storage

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: twenty
      POSTGRES_USER: twenty
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "twenty", "-d", "twenty"]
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
]
