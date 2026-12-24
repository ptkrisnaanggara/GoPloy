import type { ComposeTemplate } from "../templates"

export const websites: ComposeTemplate[] = [
  {
    id: "directus",
    title: "Directus",
    description: "Headless CMS and API for your data",
    category: "websites",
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
    id: "drupal",
    title: "Drupal",
    description: "Content management system for larger websites",
    category: "websites",
    port: 80,
    secrets: ["DB_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor runs the setup. Choose PostgreSQL, then under Advanced options host db; user and database are drupal, the password is DB_PASSWORD.",
    content: `services:
  drupal:
    image: drupal:11-apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    volumes:
      - modules:/var/www/html/modules
      - profiles:/var/www/html/profiles
      - themes:/var/www/html/themes
      - sites:/var/www/html/sites

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: drupal
      POSTGRES_USER: drupal
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "drupal", "-d", "drupal"]
      start_period: 30s
      interval: 5s
      timeout: 5s
      retries: 12

volumes:
  modules:
  profiles:
  themes:
  sites:
  db:
`,
  },
  {
    id: "ghost",
    title: "Ghost + MySQL",
    description: "Blog and newsletter",
    category: "websites",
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
    id: "joomla",
    title: "Joomla",
    description: "Content management system for websites",
    category: "websites",
    port: 80,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor creates the admin account. The database fields: host db, user and database joomla, password DB_PASSWORD.",
    content: `services:
  joomla:
    image: joomla:6-apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "80"
    environment:
      JOOMLA_DB_HOST: db
      JOOMLA_DB_USER: joomla
      JOOMLA_DB_NAME: joomla
      JOOMLA_DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - site:/var/www/html

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: joomla
      MARIADB_USER: joomla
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
    id: "wordpress",
    title: "WordPress + MariaDB",
    description: "Website or blog with its own database",
    category: "websites",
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
    id: "yourls",
    title: "YOURLS",
    description: "Your own URL shortener",
    category: "websites",
    port: 8080,
    secrets: ["DB_PASSWORD", "DB_ROOT_PASSWORD", "ADMIN_PASSWORD", "YOURLS_COOKIE_KEY"],
    note: "Set YOURLS_URL to the final address first, because short links use it. Then open /admin/, install it with one click and sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  yourls:
    image: yourls:1.10-apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    expose:
      - "8080"
    environment:
      # Public address, for example https://go.example.com
      YOURLS_SITE: \${YOURLS_URL:-http://localhost}
      YOURLS_USER: \${ADMIN_USER:-admin}
      YOURLS_PASS: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      YOURLS_COOKIEKEY: \${YOURLS_COOKIE_KEY:?YOURLS_COOKIE_KEY is required}
      YOURLS_DB_HOST: db
      YOURLS_DB_NAME: yourls
      YOURLS_DB_USER: yourls
      YOURLS_DB_PASS: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - content:/var/www/html/user

  db:
    image: mariadb:11.8
    restart: unless-stopped
    environment:
      MARIADB_DATABASE: yourls
      MARIADB_USER: yourls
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
  content:
  db:
`,
  },
]
