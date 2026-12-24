import type { ComposeTemplate } from "../templates"

export const databases: ComposeTemplate[] = [
  {
    id: "adminer",
    title: "Adminer",
    description: "Browse any SQL database from one small page",
    category: "databases",
    port: 8080,
    secrets: [],
    note: "Sign in with the host, user and password of a database. Anyone with the address sees the sign-in page, so stop the service when you do not need it.",
    content: `services:
  adminer:
    image: adminer:6
    restart: unless-stopped
    # The image listens on IPv6, which fails on a server that has it turned off.
    command: ["php", "-S", "0.0.0.0:8080", "-t", "/var/www/html"]
    expose:
      - "8080"
`,
  },
  {
    id: "cloudbeaver",
    title: "CloudBeaver",
    description: "Web client for SQL databases, from the makers of DBeaver",
    category: "databases",
    port: 8978,
    secrets: [],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  cloudbeaver:
    image: dbeaver/cloudbeaver:26.3
    restart: unless-stopped
    expose:
      - "8978"
    volumes:
      - data:/opt/cloudbeaver/workspace

volumes:
  data:
`,
  },
  {
    id: "dbgate",
    title: "DbGate",
    description: "Client for SQL databases, MongoDB and Redis",
    category: "databases",
    port: 3000,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD.",
    content: `services:
  dbgate:
    image: dbgate/dbgate:7.4.0
    restart: unless-stopped
    expose:
      - "3000"
    environment:
      LOGINS: admin
      LOGIN_PASSWORD_admin: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - data:/root/.dbgate

volumes:
  data:
`,
  },
  {
    id: "pgadmin",
    title: "pgAdmin",
    description: "Manage PostgreSQL databases",
    category: "databases",
    port: 80,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin@example.com with ADMIN_PASSWORD. Set ADMIN_EMAIL before the first deploy to use your own address.",
    content: `services:
  pgadmin:
    image: dpage/pgadmin4:9.20
    restart: unless-stopped
    expose:
      - "80"
    environment:
      PGADMIN_DEFAULT_EMAIL: \${ADMIN_EMAIL:-admin@example.com}
      PGADMIN_DEFAULT_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      # The image listens on IPv6, which fails on a server that has it turned off.
      PGADMIN_LISTEN_ADDRESS: 0.0.0.0
    volumes:
      - data:/var/lib/pgadmin

volumes:
  data:
`,
  },
  {
    id: "phpmyadmin",
    title: "phpMyAdmin",
    description: "Manage MySQL and MariaDB databases",
    category: "databases",
    port: 80,
    secrets: [],
    note: "Sign in with the host, user and password of a database. Anyone with the address sees the sign-in page, so stop the service when you do not need it.",
    content: `services:
  phpmyadmin:
    image: phpmyadmin:5.2
    restart: unless-stopped
    expose:
      - "80"
    environment:
      # Let the sign-in page ask for the host of the database.
      PMA_ARBITRARY: "1"
      UPLOAD_LIMIT: 256M
`,
  },
]
