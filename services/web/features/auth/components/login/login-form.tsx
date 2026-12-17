"use client"

import { useState } from "react"
import { zodResolver } from "@hookform/resolvers/zod"
import { AtSignIcon, SquareUnlock02Icon } from "@hugeicons/core-free-icons"
import { useForm } from "react-hook-form"

import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { Checkbox } from "@/components/ui/checkbox"
import { ErrorPill } from "@/components/ui/error-pill"
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { PasswordInput } from "@/components/ui/password-input"
import { AuthCard } from "@/features/auth/components/auth-card"
import { TurnstileField } from "@/features/auth/components/turnstile-field"
import { AUTH_COPY } from "@/features/auth/constants"
import { useCredentialsAuth } from "@/features/auth/hooks/use-credentials-auth"
import { useTurnstile } from "@/features/auth/hooks/use-turnstile"
import { LoginSchema } from "@/features/auth/schemas/auth"
import type { LoginValues } from "@/features/auth/schemas/types"

import type { LoginFormProps } from "./interfaces"

export function LoginForm({ callbackUrl, initialError }: LoginFormProps) {
  const [rememberMe, setRememberMe] = useState(false)
  const turnstile = useTurnstile()
  const auth = useCredentialsAuth("login")
  const form = useForm<LoginValues>({
    resolver: zodResolver(LoginSchema),
    defaultValues: { email: "", password: "" },
    mode: "onBlur",
  })
  const { isValid, isSubmitting } = form.formState

  const onSubmit = (values: LoginValues) => {
    if (!turnstile.token) return

    auth.submit({
      email: values.email,
      password: values.password,
      turnstileToken: turnstile.token,
    })
  }

  return (
    <AuthCard
      label={AUTH_COPY.login.label}
      title={AUTH_COPY.login.title}
      backHref={AUTH_COPY.login.backHref}
      backLabel={AUTH_COPY.login.backLabel}
      callbackUrl={callbackUrl}
    >
      {initialError ? <ErrorPill>{initialError}</ErrorPill> : null}
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4">
          <FormField
            control={form.control}
            name="email"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{AUTH_COPY.fields.email.label}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    icon={AtSignIcon}
                    type="email"
                    autoComplete="email"
                    placeholder={AUTH_COPY.fields.email.placeholder}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="password"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{AUTH_COPY.fields.password.label}</FormLabel>
                <FormControl>
                  <PasswordInput
                    {...field}
                    icon={SquareUnlock02Icon}
                    autoComplete="current-password"
                    placeholder={AUTH_COPY.fields.password.placeholder}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <div className="flex items-center gap-2">
            <Checkbox
              id="remember"
              checked={rememberMe}
              onCheckedChange={(checked) => setRememberMe(checked === true)}
            />
            <Label htmlFor="remember">{AUTH_COPY.fields.rememberMe}</Label>
          </div>
          <div className="flex justify-center pt-2">
            <TurnstileField turnstile={turnstile} />
          </div>
          {turnstile.errorMessage || auth.errorMessage ? (
            <ErrorPill>{turnstile.errorMessage ?? auth.errorMessage}</ErrorPill>
          ) : null}
          <Button
            type="submit"
            variant="brand"
            size="cta-sm"
            disabled={isSubmitting || auth.isPending || !isValid || !turnstile.token}
            className="w-full"
          >
            {isSubmitting || auth.isPending ? AUTH_COPY.login.submitting : AUTH_COPY.login.submit}
            {isSubmitting || auth.isPending ? <Spinner className="size-5" /> : null}
          </Button>
        </form>
      </Form>
    </AuthCard>
  )
}
