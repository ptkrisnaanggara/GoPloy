import type { ComposeTemplate } from "../templates"

export const home: ComposeTemplate[] = [
  {
    id: "grocy",
    title: "Grocy",
    description: "Groceries, chores and stock of your household",
    category: "home",
    port: 80,
    secrets: [],
    note: "Sign in as admin with the password admin, and change that password right away.",
    content: `services:
  grocy:
    image: lscr.io/linuxserver/grocy:4.8.0
    restart: unless-stopped
    expose:
      - "80"
    environment:
      TZ: \${TZ:-UTC}
    volumes:
      - config:/config

volumes:
  config:
`,
  },
  {
    id: "homebox",
    title: "Homebox",
    description: "Inventory of the things you own",
    category: "home",
    port: 7745,
    secrets: ["HOMEBOX_API_KEY_PEPPER"],
    note: "Create your account right after the deploy, then set HOMEBOX_ALLOW_SIGNUP=false.",
    content: `services:
  homebox:
    image: ghcr.io/sysadminsmedia/homebox:0.27
    restart: unless-stopped
    expose:
      - "7745"
    environment:
      HBOX_AUTH_API_KEY_PEPPER: \${HOMEBOX_API_KEY_PEPPER:?HOMEBOX_API_KEY_PEPPER is required}
      HBOX_OPTIONS_ALLOW_REGISTRATION: \${HOMEBOX_ALLOW_SIGNUP:-true}
    volumes:
      - data:/data

volumes:
  data:
`,
  },
  {
    id: "mealie",
    title: "Mealie",
    description: "Recipes, meal plans and shopping lists",
    category: "home",
    port: 9000,
    secrets: [],
    note: "Sign in as changeme@example.com with the password MyPassword, and change both right away.",
    content: `services:
  mealie:
    image: ghcr.io/mealie-recipes/mealie:v3.33.0
    restart: unless-stopped
    expose:
      - "9000"
    environment:
      # Public address, for example https://recipes.example.com
      BASE_URL: \${MEALIE_URL:-http://localhost:9000}
      ALLOW_SIGNUP: "false"
    volumes:
      - data:/app/data

volumes:
  data:
`,
  },
]
