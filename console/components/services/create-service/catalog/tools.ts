import type { ComposeTemplate } from "../templates"

export const tools: ComposeTemplate[] = [
  {
    id: "convertx",
    title: "ConvertX",
    description: "Convert files between hundreds of formats",
    category: "tools",
    port: 3000,
    secrets: ["JWT_SECRET"],
    note: "Open the site right after the deploy: the first visitor creates the account, and sign-up closes after that. Signing in needs HTTPS unless HTTP_ALLOWED=true.",
    content: `services:
  convertx:
    image: ghcr.io/c4illin/convertx:v0.20.0
    restart: unless-stopped
    expose:
      - "3000"
    environment:
      JWT_SECRET: \${JWT_SECRET:?JWT_SECRET is required}
      # Set to false once the site has a domain with HTTPS.
      HTTP_ALLOWED: \${HTTP_ALLOWED:-true}
    volumes:
      - data:/app/data

volumes:
  data:
`,
  },
  {
    id: "cyberchef",
    title: "CyberChef",
    description: "Encode, decrypt, compress and analyze data",
    category: "tools",
    port: 8080,
    secrets: [],
    note: "There is no sign-in: anyone with the address can use it. Everything runs in the browser.",
    content: `services:
  cyberchef:
    image: ghcr.io/gchq/cyberchef:11.7
    restart: unless-stopped
    expose:
      - "8080"
`,
  },
  {
    id: "drawio",
    title: "draw.io",
    description: "Flowcharts, network and UML diagrams",
    category: "tools",
    port: 8080,
    secrets: [],
    note: "There is no sign-in. Diagrams are saved on the computer of each visitor, not on the server.",
    content: `services:
  drawio:
    image: jgraph/drawio:33.0.9
    restart: unless-stopped
    expose:
      - "8080"
`,
  },
  {
    id: "excalidraw",
    title: "Excalidraw",
    description: "Whiteboard for hand-drawn style diagrams",
    category: "tools",
    port: 80,
    secrets: [],
    note: "There is no sign-in. Drawings stay in the browser of each visitor; live collaboration is not included.",
    content: `services:
  excalidraw:
    image: excalidraw/excalidraw:latest
    restart: unless-stopped
    expose:
      - "80"
`,
  },
  {
    id: "homarr",
    title: "Homarr",
    description: "Start page with links and widgets for your apps",
    category: "tools",
    port: 7575,
    secrets: ["HOMARR_ENCRYPTION_KEY"],
    secretLengths: { HOMARR_ENCRYPTION_KEY: 64 },
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  homarr:
    image: ghcr.io/homarr-labs/homarr:v2.17
    restart: unless-stopped
    expose:
      - "7575"
    environment:
      SECRET_ENCRYPTION_KEY: \${HOMARR_ENCRYPTION_KEY:?HOMARR_ENCRYPTION_KEY is required}
    volumes:
      - data:/appdata

volumes:
  data:
`,
  },
  {
    id: "it-tools",
    title: "IT Tools",
    description: "Everyday tools for developers, in the browser",
    category: "tools",
    port: 80,
    secrets: [],
    note: "There is no sign-in: anyone with the address can use it. Nothing is stored on the server.",
    content: `services:
  it-tools:
    image: corentinth/it-tools:2024.10.22-7ca5933
    restart: unless-stopped
    expose:
      - "80"
`,
  },
  {
    id: "pairdrop",
    title: "PairDrop",
    description: "Send files between devices in the browser",
    category: "tools",
    port: 3000,
    secrets: [],
    note: "There is no sign-in. Files go directly from device to device and are not stored on the server. Needs a domain with HTTPS.",
    content: `services:
  pairdrop:
    image: ghcr.io/schlagmichdoch/pairdrop:v1.11.2
    restart: unless-stopped
    expose:
      - "3000"
    environment:
      # Read the address of the visitor from Traefik.
      RATE_LIMIT: "1"
`,
  },
  {
    id: "privatebin",
    title: "PrivateBin",
    description: "Encrypted text snippets that delete themselves",
    category: "tools",
    port: 8080,
    secrets: [],
    note: "Anyone with the address can create a snippet. Creating and reading one needs a domain with HTTPS.",
    content: `services:
  privatebin:
    image: privatebin/nginx-fpm-alpine:2.1.1
    restart: unless-stopped
    expose:
      - "8080"
    volumes:
      - data:/srv/data

volumes:
  data:
`,
  },
  {
    id: "searxng",
    title: "SearXNG",
    description: "Private search across many search engines",
    category: "tools",
    port: 8080,
    secrets: ["SEARXNG_SECRET"],
    note: "There is no sign-in: anyone with the address can search. Set SEARXNG_URL to the final address.",
    content: `services:
  searxng:
    image: searxng/searxng:latest
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      SEARXNG_SECRET: \${SEARXNG_SECRET:?SEARXNG_SECRET is required}
      # The image listens on IPv6, which fails on a server that has it turned off.
      GRANIAN_HOST: 0.0.0.0
      # Public address, for example https://search.example.com/
      SEARXNG_BASE_URL: \${SEARXNG_URL:-http://localhost:8080/}
    volumes:
      - config:/etc/searxng
      - cache:/var/cache/searxng

volumes:
  config:
  cache:
`,
  },
  {
    id: "stirling-pdf",
    title: "Stirling PDF",
    description: "Merge, split, convert and sign PDF files",
    category: "tools",
    port: 8080,
    secrets: ["ADMIN_PASSWORD"],
    note: "Sign in as admin with ADMIN_PASSWORD. The first start takes about a minute.",
    content: `services:
  stirling-pdf:
    image: stirlingtools/stirling-pdf:3.6.2
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      SECURITY_ENABLELOGIN: "true"
      SECURITY_INITIALLOGIN_USERNAME: \${ADMIN_USER:-admin}
      SECURITY_INITIALLOGIN_PASSWORD: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
    volumes:
      - configs:/configs

volumes:
  configs:
`,
  },
]
