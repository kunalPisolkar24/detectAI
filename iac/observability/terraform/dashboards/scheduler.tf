# Scheduler board: Go maintenance jobs against the users service. Dev twin panel-identical.
module "scheduler" {
  source = "../modules/dashboard"

  account_id = var.account_id
  json = templatefile("${path.module}/scheduler/prod.tftpl", {
    account_id  = var.account_id
    environment = var.environment
  })
  scope = "scheduler"
  kind  = "service-dashboard"
  env   = var.environment
}

module "scheduler_dev" {
  source = "../modules/dashboard"

  account_id = var.account_id
  json = templatefile("${path.module}/scheduler/dev.tftpl", {
    account_id = var.account_id
  })
  scope = "scheduler"
  kind  = "service-dashboard"
  env   = "dev"
}
