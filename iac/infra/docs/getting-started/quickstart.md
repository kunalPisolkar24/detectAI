# Quick Start

Get the offline gate green. Plane runs (plan/apply/destroy) happen driver-side — there are no plane verbs in this directory — so the local loop is `make env` → fill `envs/.env` → `make fmt init validate test`.

## Steps

1. **Create the values file** from `iac/infra/`:

   ```sh
   cd iac/infra
   make env
   ```

   If `envs/.env` exists, this does nothing — it never overwrites.

2. **Fill the values the driver will need.** The driver supplies the four fabric ledgers (queues, cache, Atlas, Aurora) as variable maps; `envs/.env` carries the plane values those ledgers require — cache subnets, the Aurora master credentials and subnet IDs, plus the Atlas keys, project ID, SCRAM user and explicit CIDRs. The committed `.env.example` carries shape-valid dummy values for every key:

   ```ini
   CACHE_SUBNET_IDS=subnet-default-ap-southeast-2-a
   DB_MASTER_USERNAME=<aurora-master-user>
   DB_MASTER_PASSWORD=<16-char-minimum-password>
   DB_SUBNET_IDS=subnet-a,subnet-b
   MONGODB_ATLAS_PUBLIC_KEY=<atlas-public-key>
   MONGODB_ATLAS_PRIVATE_KEY=<atlas-private-key>
   MONGODB_ATLAS_PROJECT_ID=<24-hex-project-id>
   ATLAS_DB_USERNAME=<scram-user>
   ATLAS_DB_PASSWORD=<16-char-minimum-password>
   ATLAS_IP_CIDRS=<your-ip>/32
   ```

   Never commit this file. The [configuration page](configuration.md) has every key and its rule.

3. **Run the offline gate** — no plane, no credentials:

   ```sh
   make fmt init validate test
   ```

   `fmt` checks formatting, `init` initializes without a backend, `validate` checks the Terraform, and `test` runs the mocked contract tests. All four must pass before any driver run.

4. **Start the emulator** from the repository root when a driver run needs it:

   ```sh
   make -C ../.. floci-up    # http://localhost:4566
   ```

   A Floci driver run probes `/_localstack/health` and fails with a start hint if Floci is down — that probe lives in the driver, not here.

## The first-run path

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>envs/.env from the example"]
    ENV --> FILL["fill cache placement + Atlas values<br/>placeholders are refused"]
    FILL --> GATE["make fmt init validate test<br/>offline, no plane"]
    GATE --> EMU["make -C ../.. floci-up<br/>repo root, :4566"]
    EMU --> END(["end: ready for a driver run"])
```

**About Atlas and Aurora on Floci.** Floci emulates the AWS fabrics, and Atlas has no emulator at all: the driver sends an empty Atlas map on Floci, so local runs never call MongoDB Cloud. When applying through Orbit instead, a component whose resources Terraform cannot run on the plane (mongo on Floci) runs its Docker compose twin. Aurora Serverless v2 is only partially modeled by the emulator, so its ledger shape is verified by the mocked contract tests, not by emulator applies.

## Working without a plane

You can run services against the [Docker twins](../concepts/docker-twins.md) instead — ElasticMQ for SQS, a Redis container for the cache, MongoDB for storage. They are plain compose stacks in `iac/infra/docker/` and are never touched by the Terraform root.

## Next Steps

- **[Configuration](configuration.md)** — every key, its rule, and the plane flick
- **[Architecture](../concepts/architecture.md)** — how a driver run lands the fabrics
- **[Testing](../guides/testing.md)** — what the offline gates assert
