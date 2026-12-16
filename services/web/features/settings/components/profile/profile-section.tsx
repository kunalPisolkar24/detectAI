"use client"

import { useState } from "react"

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { ErrorPill } from "@/components/ui/error-pill"
import { ProfileForm } from "@/features/settings/components/profile/profile-form"
import { ProfileSummary } from "@/features/settings/components/profile/profile-summary"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { useMe } from "@/features/settings/hooks/use-me"
import { useUpdateProfile } from "@/features/settings/hooks/use-update-profile"
import type { ProfileFormValues } from "@/features/settings/schemas/types"
import { initialsFor } from "@/features/settings/utils/initials-for"

export function ProfileSection() {
  const { data: user, isPending, error, refetch, isFetching } = useMe()
  const {
    updateProfile,
    isPending: isSaving,
    errorMessage,
    reset: resetUpdate,
  } = useUpdateProfile()
  const [isEditing, setIsEditing] = useState(false)

  if (isPending) {
    return (
      <SettingsSection title="Profile" description="Your public account information.">
        <p className="text-sm text-muted-foreground">Loading profile...</p>
      </SettingsSection>
    )
  }

  if (error || !user) {
    return (
      <SettingsSection title="Profile" description="Your public account information.">
        <ErrorPill onRetry={refetch} isRetrying={isFetching}>
          Unable to load profile.
        </ErrorPill>
      </SettingsSection>
    )
  }

  function handleSave(values: ProfileFormValues) {
    updateProfile(values, { onSuccess: () => setIsEditing(false) })
  }

  return (
    <SettingsSection title="Profile" description="Your public account information.">
      <div className="rounded-xl border bg-card p-6">
        <div className="flex flex-col gap-6 sm:flex-row sm:items-start">
          <Avatar size="lg" className="size-20 shrink-0">
            <AvatarImage src={user.image ?? undefined} alt={user.name} />
            <AvatarFallback brand>{initialsFor(user.name)}</AvatarFallback>
          </Avatar>

          <div className="min-w-0 flex-1 space-y-4">
            {isEditing ? (
              <ProfileForm
                initialValues={{ firstName: user.firstName, lastName: user.lastName }}
                onSubmit={handleSave}
                onCancel={() => {
                  resetUpdate()
                  setIsEditing(false)
                }}
                isPending={isSaving}
                errorMessage={errorMessage}
              />
            ) : (
              <ProfileSummary user={user} onEdit={() => setIsEditing(true)} />
            )}
          </div>
        </div>
      </div>
    </SettingsSection>
  )
}
