"use client"

import { zodResolver } from "@hookform/resolvers/zod"
import { Save } from "lucide-react"
import { useForm } from "react-hook-form"

import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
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
import { ProfileFormSchema } from "@/features/settings/schemas/profile-form"
import type { ProfileFormValues } from "@/features/settings/schemas/types"

import type { ProfileFormProps } from "@/features/settings/components/profile/interfaces"

export function ProfileForm({
  initialValues,
  onSubmit,
  onCancel,
  isPending,
  errorMessage,
}: ProfileFormProps) {
  const form = useForm<ProfileFormValues>({
    resolver: zodResolver(ProfileFormSchema),
    defaultValues: initialValues,
    mode: "onBlur",
  })

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4">
        <div className="grid gap-4 lg:grid-cols-2">
          <FormField
            control={form.control}
            name="firstName"
            render={({ field }) => (
              <FormItem>
                <FormLabel>First name</FormLabel>
                <FormControl>
                  <Input {...field} autoComplete="given-name" disabled={isPending} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="lastName"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Last name</FormLabel>
                <FormControl>
                  <Input {...field} autoComplete="family-name" disabled={isPending} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>

        {errorMessage ? <ErrorPill className="sm:w-fit">{errorMessage}</ErrorPill> : null}

        <div className="flex flex-wrap gap-2">
          <Button type="submit" variant="brand" size="compact" disabled={isPending}>
            <Save className="size-5" aria-hidden="true" />
            <span className="inline-block translate-y-0.5">
              {isPending ? "Saving..." : "Save"}
            </span>
            {isPending ? <Spinner /> : null}
          </Button>
          <Button type="button" variant="outline" onClick={onCancel} disabled={isPending}>
            Cancel
          </Button>
        </div>
      </form>
    </Form>
  )
}
