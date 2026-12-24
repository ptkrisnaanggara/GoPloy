import type { ComposeTemplate } from "../templates"

export const ai: ComposeTemplate[] = [
  {
    id: "anythingllm",
    title: "AnythingLLM",
    description: "Chat with your documents using any AI model",
    category: "ai",
    port: 3001,
    secrets: ["ADMIN_PASSWORD", "JWT_SECRET", "ANYTHINGLLM_KEY", "ANYTHINGLLM_SALT"],
    note: "Sign in with ADMIN_PASSWORD, then choose an AI provider in the setup.",
    content: `services:
  anythingllm:
    image: mintplexlabs/anythingllm:1.21
    restart: unless-stopped
    # New volumes belong to root, and the default user could not write to them.
    user: "0:0"
    expose:
      - "3001"
    environment:
      STORAGE_DIR: /app/server/storage
      AUTH_TOKEN: \${ADMIN_PASSWORD:?ADMIN_PASSWORD is required}
      JWT_SECRET: \${JWT_SECRET:?JWT_SECRET is required}
      SIG_KEY: \${ANYTHINGLLM_KEY:?ANYTHINGLLM_KEY is required}
      SIG_SALT: \${ANYTHINGLLM_SALT:?ANYTHINGLLM_SALT is required}
    volumes:
      - data:/app/server/storage

volumes:
  data:
`,
  },
  {
    id: "flowise",
    title: "Flowise + PostgreSQL",
    description: "Build AI agents and chatbots by drag and drop",
    category: "ai",
    port: 3000,
    secrets: ["DB_PASSWORD", "FLOWISE_SECRET_KEY", "FLOWISE_JWT_SECRET", "FLOWISE_REFRESH_SECRET", "FLOWISE_SESSION_SECRET"],
    note: "Open the site right after the deploy: the first visitor creates the admin account.",
    content: `services:
  flowise:
    image: flowiseai/flowise:3.1.4
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    # New volumes belong to root, and the default user could not write to them.
    user: "0:0"
    expose:
      - "3000"
    environment:
      DATABASE_TYPE: postgres
      DATABASE_HOST: db
      DATABASE_PORT: "5432"
      DATABASE_NAME: flowise
      DATABASE_USER: flowise
      DATABASE_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
      BLOB_STORAGE_PATH: /root/.flowise/storage
      FLOWISE_SECRETKEY_OVERWRITE: \${FLOWISE_SECRET_KEY:?FLOWISE_SECRET_KEY is required}
      JWT_AUTH_TOKEN_SECRET: \${FLOWISE_JWT_SECRET:?FLOWISE_JWT_SECRET is required}
      JWT_REFRESH_TOKEN_SECRET: \${FLOWISE_REFRESH_SECRET:?FLOWISE_REFRESH_SECRET is required}
      EXPRESS_SESSION_SECRET: \${FLOWISE_SESSION_SECRET:?FLOWISE_SESSION_SECRET is required}
      # Public address, for example https://flowise.example.com
      APP_URL: \${FLOWISE_URL:-http://localhost:3000}
    volumes:
      - data:/root/.flowise

  db:
    image: postgres:17-alpine
    restart: unless-stopped
    environment:
      POSTGRES_DB: flowise
      POSTGRES_USER: flowise
      POSTGRES_PASSWORD: \${DB_PASSWORD:?DB_PASSWORD is required}
    volumes:
      - db:/var/lib/postgresql/data
    healthcheck:
      # Over TCP: the temporary server that initializes the database has none.
      test: ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "flowise", "-d", "flowise"]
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
    id: "open-webui",
    title: "Open WebUI",
    description: "Chat interface for OpenAI-compatible APIs and Ollama",
    category: "ai",
    port: 8080,
    secrets: ["WEBUI_SECRET_KEY"],
    note: "The image is several GB, so the first deploy is slow. Open the site right after: the first visitor creates the admin account.",
    content: `services:
  open-webui:
    image: ghcr.io/open-webui/open-webui:0.14
    restart: unless-stopped
    expose:
      - "8080"
    environment:
      WEBUI_SECRET_KEY: \${WEBUI_SECRET_KEY:?WEBUI_SECRET_KEY is required}
      OPENAI_API_BASE_URL: \${OPENAI_API_BASE_URL:-https://api.openai.com/v1}
      OPENAI_API_KEY: \${OPENAI_API_KEY:-}
      # Address of an Ollama server, for example http://10.0.0.5:11434
      OLLAMA_BASE_URL: \${OLLAMA_BASE_URL:-}
    volumes:
      - data:/app/backend/data

volumes:
  data:
`,
  },
  {
    id: "qdrant",
    title: "Qdrant",
    description: "Vector database for search and RAG",
    category: "ai",
    port: 6333,
    secrets: ["QDRANT_API_KEY"],
    note: "The web page is at /dashboard. Use QDRANT_API_KEY there and in your apps.",
    content: `services:
  qdrant:
    image: qdrant/qdrant:v1.21
    restart: unless-stopped
    expose:
      - "6333"
    environment:
      QDRANT__SERVICE__API_KEY: \${QDRANT_API_KEY:?QDRANT_API_KEY is required}
    volumes:
      - data:/qdrant/storage

volumes:
  data:
`,
  },
]
