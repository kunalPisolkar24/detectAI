# Recovering from duplicated dashboards

On 2026-11-08 the account briefly held two complete copies of every board, plus
duplicated alert policies — 61 names, each twice. This runbook is that
recovery, written down.

## How the incident happens

Publishing from this stack is Floci-only (Orbit TUI, `floci` plane — the
emulator's S3 bucket `detectai-observability-tfstate-000000000000` holds the
state). When the emulator's filesystem loses that bucket — container
recreation, `make floci-clean`, a purge-state teardown — terraform quietly
plans *"add everything"* on the next apply, because the boards it created live
on the New Relic side, not in the emulator. Applying blind fans out a second
full copy: 14 boards, 7 policies, the email destination, channel and workflow,
all duplicated in the same run. Orbit's plan guard refuses exactly this apply:
it checks the plan it is about to run against the live boards and stops.

The tell-tale: the TUI plan says **"N to add"** while the boards visibly exist
on the account. Never confirm that apply; an apply before state is recovered
creates the copy.

## First: recover the ledger, not the boards

On floci this is automatic. Orbit snapshots the state ledger to
`~/.local/share/orbit/detectai/state/observability/floci/` after every
successful apply and restores the latest snapshot before a plan/apply when the
emulator has forgotten it. The TUI state popup shows the ledger and snapshot
status. If a restart happened, the normal plan should say *No changes* without
any manual step. The snapshot behavior and the floci/AWS split are documented
in [configuration](../getting-started/configuration.md).

One-time migration note: snapshots written by the previous driver (tfctl) live
under `~/.local/share/tfctl/state/observability/floci/`. Copy the
`latest.tfstate` + `latest.meta.json` pair into the Orbit directory above
once; the formats are compatible and Orbit adopts them from there on.

If no snapshot exists (a fresh machine, or the backup directory was removed):

1. Restore a snapshot copied from another machine via the TUI state popup, or
2. Run **recover** in the TUI state popup — it generates `terraform/imports.tf`
   from the live New Relic plane (boards, policies, conditions, notifications)
   and applies it so those resources are **adopted** into state rather than
   created again. The plan guard runs before the apply, so a duplicate
   generation is still refused.

Only if the account already holds **two full generations** — the actual
duplication incident — continue with the destructive recovery below. The raw
telemetry survives either path; what full teardown costs is board GUIDs,
permalinks, alert IDs and incident continuity.

## Recovery of an already-duplicated plane

Everything below runs against the EU GraphQL API with the user key from
`envs/.env`. Read the current picture first:

- Run **plan** in the Orbit TUI — expect "No changes." With empty state it
  says "N to add": stop there.
- The board audit runs automatically after every apply and names any
  duplicated boards with their GUIDs in the apply result; use that (or the
  New Relic UI) to read the current generations before deleting anything.

Then, in order:

1. **Delete the orphan board generation.** `dashboardDelete` takes one GUID per
   call; pages tag along with their parent board, so delete parents only:

   ```graphql
   mutation($g: EntityGuid!) { dashboardDelete(guid: $g) { status } }
   ```

   Keep one generation alive until the re-apply below finishes (the newest
   usually — its GUIDs are what the lost state was creating on Nov 8). Delete
   the older generation, plus any board outside the declared set (untagged,
   older creation date).

2. **Delete both copies of the alert plane** — state is empty either way, the
   apply recreates them fresh. The workflow first (its issue filter references
   policy ids), then channels, destinations, then all `detectai-*` policies:

   ```graphql
   mutation { aiWorkflowsDeleteWorkflow(accountId: 6428768, id: "<uuid>") { id } }
   mutation { aiNotificationsDeleteChannel(accountId: 6428768, channelId: "<uuid>") { ids } }
   mutation { aiNotificationsDeleteDestination(accountId: 6428768, destinationId: "<uuid>") { ids } }
   mutation { alertsPolicyDelete(accountId: 6428768, id: "<id>") { id } }
   ```

   The policy delete evicts its conditions with it.

3. **Re-apply from the stack's HEAD** so state, git and the account agree:
   run **apply** in the Orbit TUI — it ends with the board audit in the
   result notes.

4. **Delete the generation you kept alive in step 1** — the same
   `dashboardDelete` mutation, this time on the surviving twin parents.

5. **Verify**: TUI plan → *"No changes."* and the apply-time board audit →
   clean.

## Notes

- Ownerless page entities (boards whose parent is long gone, e.g. the loadtest
  pages) fail both `dashboardDelete` and `entityDelete` — they are index
  remnants that leave entity search on their own. The board audit warns about
  unmanaged boards and pages instead of failing on them.
- The board audit runs after every apply automatically; any fresh apply that
  produces a second copy fails the apply result instead of sitting silently
  in the UI for a week.
- Applies are also guarded *before* they run: Orbit plans to a saved plan
  file, checks it against the live boards, and refuses the apply if it
  proposes creating a board that is already live on the account. A brand
  new board still applies normally.
