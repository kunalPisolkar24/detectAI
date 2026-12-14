export const AUTH_COPY = {
  login: {
    label: "Sign In",
    title: "Welcome Back",
    backHref: "/signup",
    backLabel: "Don't have an account? Sign up here.",
    submit: "SIGN IN",
    submitting: "Signing in...",
  },
  signup: {
    label: "Create Account",
    title: "Get Started",
    backHref: "/login",
    backLabel: "Already have an account? Login here.",
    submit: "CREATE ACCOUNT",
    submitting: "Creating account...",
  },
  social: {
    divider: "Or continue with",
    google: "Continue with Google",
    github: "Continue with GitHub",
  },
  fields: {
    firstName: { label: "First Name", placeholder: "John" },
    lastName: { label: "Last Name", placeholder: "Doe" },
    email: { label: "Email", placeholder: "you@example.com" },
    password: { label: "Password", placeholder: "••••••••" },
    confirmPassword: { label: "Confirm Password", placeholder: "••••••••" },
    rememberMe: "Remember me",
  },
  turnstile: {
    config: "Human verification is unavailable right now.",
    expired: "Verification expired. Retry to continue.",
    timeout: "Verification timed out. Retry to continue.",
    unsupported: "Your browser could not load human verification.",
    fallback: "Verification failed. Retry to continue.",
    retry: "Retry verification",
  },
} as const

export const AUTH_ERROR_MESSAGES: Record<string, string> = {
  invalid_credentials: "Invalid email or password.",
  email_taken: "An account with this email already exists.",
  captcha_failed: "Verification failed. Retry to continue.",
  service_unavailable: "Authentication is unavailable right now.",
  verification_failed: "We could not verify your social account.",
  email_unverified: "Use a social account with a verified email address.",
  provider_linked: "This social account is already linked to another account.",
  email_mismatch: "Use a social account with the same email as your account.",
  session_expired: "Your session expired. Sign in again and retry.",
  invalid_argument: "That link request was invalid. Try again.",
  unknown: "Something went wrong. Please try again.",
}

export const TURNSTILE_ERROR_MESSAGES: Record<string, string> = {
  expired: AUTH_COPY.turnstile.expired,
  timeout: AUTH_COPY.turnstile.timeout,
  unsupported: AUTH_COPY.turnstile.unsupported,
  config: AUTH_COPY.turnstile.config,
}
