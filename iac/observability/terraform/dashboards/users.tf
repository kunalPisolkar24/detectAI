# Users board: identity/session/profile service, payments, and chats/inference facades. Dev twin panel-identical.
module "users" {
  source = "../modules/dashboard"

  account_id = var.account_id
  json = templatefile("${path.module}/users/prod.tftpl", {
    account_id  = var.account_id
    environment = var.environment
  })
  scope = "users"
  kind  = "service-dashboard"
  env   = var.environment
}

module "users_dev" {
  source = "../modules/dashboard"

  account_id = var.account_id
  json = templatefile("${path.module}/users/dev.tftpl", {
    account_id = var.account_id
  })
  scope = "users"
  kind  = "service-dashboard"
  env   = "dev"
}
