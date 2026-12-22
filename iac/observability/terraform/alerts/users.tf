# Users: ConnectRPC error share, orphaned payment events, and Postgres
# unavailable-class datastore failures. The service stamps
# deployment.environment itself (the ENV_TYPE flick via boot wiring) and
# pushes straight to New Relic, outside the collector.
module "users_rpc_error_share" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["users"].id
  name        = "Users RPC error share high"
  description = "ConnectRPC error share above 2% for 10 minutes."

  query = "FROM Span SELECT percentage(count(*), WHERE error = true) AS `error %` WHERE deployment.environment = '${var.environment}' AND service.name = 'users' AND rpc.system = 'connect_rpc'"

  critical = {
    operator    = "above"
    threshold   = 2
    duration    = 600
    occurrences = "ALL"
  }
}

module "users_payment_events_orphaned" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["users"].id
  name        = "Users payment events orphaned"
  description = "Payment events the users service orphaned during ProcessBatch (users_payment_events_total outcome=orphaned above zero)."

  query = "FROM Metric SELECT sum(`users_payment_events_total`) AS `orphaned` WHERE service.name = 'users' AND deployment.environment = '${var.environment}' AND outcome = 'orphaned'"

  critical = {
    operator    = "above"
    threshold   = 0
    duration    = 180
    occurrences = "ALL"
  }
}

module "users_datastore_unavailable" {
  source = "../modules/alert-condition"

  account_id  = var.account_id
  policy_id   = newrelic_alert_policy.area["users"].id
  name        = "Users datastore unavailable"
  description = "Postgres unavailable-class datastore operations (result=unavailable) above 1/min for 5 minutes. Starting threshold: tune after the first live week."

  query = "FROM Metric SELECT rate(sum(`users_datastore_operations_total`), 1 minute) AS `unavailable/min` WHERE service.name = 'users' AND deployment.environment = '${var.environment}' AND result = 'unavailable'"

  critical = {
    operator    = "above"
    threshold   = 1
    duration    = 300
    occurrences = "ALL"
  }
}
