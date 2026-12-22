# Scheduler: job failures from the jobs counter, orphaned payment events from
# the runner's completion log. Durations stay short: jobs are sparse, so one
# failure is a spike in a 60s window, not a sustained rate.
module "scheduler_job_failures" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["scheduler"].id
  name        = "Scheduler job failures"
  description = "Any scheduler job run recorded an error (scheduler_job_failures_total above zero)."
  query       = "FROM Metric SELECT sum(`scheduler_job_failures_total`) AS `failures` WHERE service.name = 'scheduler' AND deployment.environment = '${var.environment}'"

  critical = {
    operator    = "above"
    threshold   = 0
    duration    = 180
    occurrences = "ALL"
  }
}

module "scheduler_orphaned_events" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["scheduler"].id
  name        = "Scheduler payment events orphaned"
  description = "Payment events the users service orphaned during payment-events-process (orphaned counter on the job completed log above zero)."
  query       = "FROM Log SELECT sum(orphaned) AS `orphaned` WHERE service.name = 'scheduler' AND deployment.environment = '${var.environment}' AND message = 'job completed' AND job = 'payment-events-process'"

  critical = {
    operator    = "above"
    threshold   = 0
    duration    = 180
    occurrences = "ALL"
  }
}
