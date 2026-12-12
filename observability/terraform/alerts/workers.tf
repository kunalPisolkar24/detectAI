# Workers: batch failures from the jobs counter, and the per-message failure
# share from the runner's batch completed log. Durations stay short: batches
# are sparse under low load, so a failure is a spike inside one aggregation
# window, not a sustained rate.
module "workers_job_failures" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["workers"].id
  name        = "Workers job failures"
  description = "Any payment batch recorded a failed message (workers_job_failures_total above zero)."
  query       = "FROM Metric SELECT sum(`workers_job_failures_total`) AS `failures` WHERE service.name = 'workers' AND deployment.environment = '${var.environment}'"

  critical = {
    operator    = "above"
    threshold   = 0
    duration    = 180
    occurrences = "ALL"
  }
}

module "workers_message_failure_share" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["workers"].id
  name        = "Workers message failure share high"
  description = "Failed messages as a share of all messages across completed payment batches (failed / (succeeded + failed) on the batch completed log)."
  query       = "FROM Log SELECT 100 * sum(failed) / (sum(succeeded) + sum(failed)) AS `failure %` WHERE service.name = 'workers' AND deployment.environment = '${var.environment}' AND message = 'batch completed'"

  warning = {
    operator    = "above"
    threshold   = 10
    duration    = 300
    occurrences = "ALL"
  }

  critical = {
    operator    = "above"
    threshold   = 25
    duration    = 300
    occurrences = "ALL"
  }
}
