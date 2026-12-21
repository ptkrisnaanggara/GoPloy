import type { Metadata } from "next"

import { LoginView } from "@/components/login-view"

export const metadata: Metadata = {
  title: "Sign In",
  description: "Sign in to GoPloy.",
}

export default function LoginPage() {
  return <LoginView />
}
