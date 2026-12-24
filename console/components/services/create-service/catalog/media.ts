import type { ComposeTemplate } from "../templates"

export const media: ComposeTemplate[] = [
  {
    id: "audiobookshelf",
    title: "Audiobookshelf",
    description: "Server for audiobooks and podcasts",
    category: "media",
    port: 80,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account. Your files go in the volumes mounted at /audiobooks and /podcasts.",
    content: `services:
  audiobookshelf:
    image: ghcr.io/advplyr/audiobookshelf:3.0.1
    restart: unless-stopped
    expose:
      - "80"
    volumes:
      - config:/config
      - metadata:/metadata
      - audiobooks:/audiobooks
      - podcasts:/podcasts

volumes:
  config:
  metadata:
  audiobooks:
  podcasts:
`,
  },
  {
    id: "filebrowser",
    title: "File Browser",
    description: "Manage and share files in the browser",
    category: "media",
    port: 80,
    secrets: [],
    note: "Sign in as admin. The password is random and appears once, in the runtime logs of the first start.",
    content: `services:
  filebrowser:
    image: filebrowser/filebrowser:v2.63.23
    restart: unless-stopped
    expose:
      - "80"
    volumes:
      - files:/srv
      - database:/database
      - config:/config

volumes:
  files:
  database:
  config:
`,
  },
  {
    id: "immich",
    title: "Immich",
    description: "Back up and browse photos and videos, like Google Photos",
    category: "media",
    port: 2283,
    secrets: ["DB_PASSWORD"],
    note: "Open the site right after the deploy: the first visitor creates the admin account. Then set the address in the mobile app. Needs about 4 GB of memory.",
    content: `services:
  immich:
    image: ghcr.io/immich-app/immich-server:v3
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    expose:
      - "2283"
    environment:
      DB_HOSTNAME: db
      DB_USERNAME: immich
      DB_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      DB_DATABASE_NAME: immich
      REDIS_HOSTNAME: redis
      IMMICH_HOST: 0.0.0.0
      IMMICH_TRUSTED_PROXIES: 10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
      TZ: \${TZ:-UTC}
    volumes:
      - library:/data

  immich-machine-learning:
    image: ghcr.io/immich-app/immich-machine-learning:v3
    restart: unless-stopped
    environment:
      # Search by content and faces; downloads its models on first use.
      IMMICH_HOST: 0.0.0.0
    volumes:
      - models:/cache

  db:
    image: ghcr.io/immich-app/postgres:14-vectorchord0.4.3-pgvectors0.2.0
    restart: unless-stopped
    environment:
      POSTGRES_DB: immich
      POSTGRES_USER: immich
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      POSTGRES_INITDB_ARGS: --data-checksums
    shm_size: 128mb
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "immich", "-d", "immich"]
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
  library:
  models:
  db:
  redis:
`,
  },
  {
    id: "jellyfin",
    title: "Jellyfin",
    description: "Stream your films, series and music",
    category: "media",
    port: 8096,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor runs the setup. Your files go in the media volume, mounted at /media.",
    content: `services:
  jellyfin:
    image: jellyfin/jellyfin:12
    restart: unless-stopped
    expose:
      - "8096"
    environment:
      # Public address, for example https://media.example.com
      JELLYFIN_PublishedServerUrl: \${JELLYFIN_URL:-}
    volumes:
      - config:/config
      - cache:/cache
      - media:/media

volumes:
  config:
  cache:
  media:
`,
  },
  {
    id: "navidrome",
    title: "Navidrome",
    description: "Stream your own music collection",
    category: "media",
    port: 4533,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account. Your files go in the music volume, mounted at /music.",
    content: `services:
  navidrome:
    image: deluan/navidrome:0.66.0
    restart: unless-stopped
    expose:
      - "4533"
    volumes:
      - data:/data
      - music:/music

volumes:
  data:
  music:
`,
  },
  {
    id: "nextcloud",
    title: "Nextcloud + MariaDB",
    description: "File storage and sharing for your team",
    category: "media",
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
]
