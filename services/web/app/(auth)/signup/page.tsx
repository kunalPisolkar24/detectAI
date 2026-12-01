import type { Metadata } from "next"

import { SignupForm } from "@/features/auth/components/signup"
import { isPreview } from "@/lib/config/env"

export const metadata: Metadata = {
  title: "Sign up | Detect AI",
  description: "Create a new account",
}

export default function SignupPage() {
  return <SignupForm showSocial={!isPreview} />
}
