"use client"

import { useState } from "react"
import { BadgeCheck, Calendar, CircleAlert } from "lucide-react"

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ProfileForm } from "@/features/settings/components/profile-form"
import { SettingsSection } from "@/features/settings/components/settings-section"
import { useMe } from "@/features/settings/hooks/use-me"
import { useUpdateProfile } from "@/features/settings/hooks/use-update-profile"
import type { ProfileFormValues } from "@/features/settings/schemas/profile-form"
import { formatDate } from "@/features/settings/utils/format-date"

function initialsFor(name: string): string {
  const initials = name
    .split(" ")
    .filter(Boolean)
    .map((part) => part[0])
    .join("")
    .slice(0, 2)
    .toUpperCase()
  return initials || "U"
}

export function ProfileSection() {
  const { data: user, isPending, error } = useMe()
  const {
    updateProfile,
    isPending: isSaving,
    errorMessage,
    reset: resetUpdate,
    isEditable,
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
        <p className="text-sm text-destructive">Unable to load profile.</p>
      </SettingsSection>
    )
  }

  const memberSince = formatDate(user.createdAt)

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
              <>
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <h3 className="truncate text-xl font-semibold">{user.name}</h3>
                    <p className="truncate text-sm text-muted-foreground">{user.email}</p>
                  </div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => setIsEditing(true)}
                    disabled={!isEditable}
                  >
                    Edit profile
                  </Button>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  {user.emailVerified ? (
                    <Badge variant="success">
                      <BadgeCheck aria-hidden="true" />
                      Email verified
                    </Badge>
                  ) : (
                    <Badge variant="outline">
                      <CircleAlert aria-hidden="true" />
                      Email not verified
                    </Badge>
                  )}
                  {memberSince ? (
                    <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                      <Calendar className="size-4" aria-hidden="true" />
                      Member since {memberSince}
                    </span>
                  ) : null}
                </div>

                {!isEditable ? (
                  <p className="text-xs text-muted-foreground">
                    Profile editing is coming soon.
                  </p>
                ) : null}
              </>
            )}
          </div>
        </div>
      </div>
    </SettingsSection>
  )
}
