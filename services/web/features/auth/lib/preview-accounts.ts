import Dexie, { type Table } from "dexie"

export type PreviewAccount = {
  email: string
  id: string
  name: string
  firstName: string
  lastName: string
  passwordHash: string
  createdAt: number
}

type NewAccount = {
  email: string
  password: string
  firstName: string
  lastName: string
}

export class PreviewAccountExistsError extends Error {}
export class PreviewInvalidPasswordError extends Error {}
export class PreviewAccountNotFoundError extends Error {}

class PreviewAuthDB extends Dexie {
  accounts!: Table<PreviewAccount, string>

  constructor() {
    super("preview-auth")
    this.version(1).stores({ accounts: "email" })
  }
}

let dbInstance: PreviewAuthDB | null = null

function getDB(): PreviewAuthDB {
  if (typeof window === "undefined" || typeof indexedDB === "undefined") {
    throw new Error("Preview accounts require a browser with IndexedDB")
  }
  if (!dbInstance) dbInstance = new PreviewAuthDB()
  return dbInstance
}

function normalizeEmail(email: string): string {
  return email.trim().toLowerCase()
}

async function hashPassword(password: string): Promise<string> {
  const bytes = new TextEncoder().encode(password)
  const digest = await crypto.subtle.digest("SHA-256", bytes)
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("")
}

function namesFromEmail(email: string): { firstName: string; lastName: string } {
  const parts = (email.split("@")[0] || "Preview").split(/[._-]/)
  return {
    firstName: parts[0] || "Preview",
    lastName: parts.slice(1).join(" ") || "User",
  }
}

async function insertAccount(input: NewAccount): Promise<PreviewAccount> {
  const db = getDB()
  const email = normalizeEmail(input.email)
  const passwordHash = await hashPassword(input.password)

  return db.transaction("rw", db.accounts, async () => {
    if (await db.accounts.get(email)) throw new PreviewAccountExistsError()

    const account: PreviewAccount = {
      email,
      id: `preview-${email}`,
      name: `${input.firstName} ${input.lastName}`.trim(),
      firstName: input.firstName,
      lastName: input.lastName,
      passwordHash,
      createdAt: Date.now(),
    }
    await db.accounts.add(account)
    return account
  })
}

export async function createPreviewAccount(input: NewAccount): Promise<PreviewAccount> {
  return insertAccount({
    ...input,
    firstName: input.firstName.trim() || namesFromEmail(input.email).firstName,
    lastName: input.lastName.trim() || namesFromEmail(input.email).lastName,
  })
}

export async function updatePreviewAccount(
  email: string,
  input: { firstName: string; lastName: string },
): Promise<PreviewAccount> {
  const normalized = normalizeEmail(email)
  const firstName = input.firstName.trim()
  const lastName = input.lastName.trim()
  const name = `${firstName} ${lastName}`.trim()
  const db = getDB()

  return db.transaction("rw", db.accounts, async () => {
    const existing = await db.accounts.get(normalized)
    if (!existing) throw new PreviewAccountNotFoundError()

    await db.accounts.update(normalized, { firstName, lastName, name })
    return { ...existing, firstName, lastName, name }
  })
}

export async function ensurePreviewAccount(
  input: Pick<NewAccount, "email" | "password">,
): Promise<PreviewAccount> {
  const email = normalizeEmail(input.email)
  const existing = await getDB().accounts.get(email)
  if (existing) {
    if (existing.passwordHash !== (await hashPassword(input.password))) {
      throw new PreviewInvalidPasswordError()
    }
    return existing
  }

  return insertAccount({ ...input, ...namesFromEmail(email) })
}
