# Boards keyed with prod unsuffixed and dev twins under <key>-dev. The two
# platform boards are prod-only.
locals {
  boards = {
    overview              = module.overview
    datastores            = module.datastores
    web                   = module.web
    "web-dev"             = module.web_dev
    "payment-webhook"     = module.payment_webhook
    "payment-webhook-dev" = module.payment_webhook_dev
    workers               = module.workers
    "workers-dev"         = module.workers_dev
    inference             = module.inference
    "inference-dev"       = module.inference_dev
    "document-parser"     = module.document_parser
    "document-parser-dev" = module.document_parser_dev
    chats                 = module.chats
    "chats-dev"           = module.chats_dev
    scheduler             = module.scheduler
    "scheduler-dev"       = module.scheduler_dev
    users                 = module.users
    "users-dev"           = module.users_dev
  }
}

output "boards" {
  description = "Dashboards by key: id, guid, permalink and the rendered json."
  value = {
    for key, board in local.boards : key => {
      id        = board.id
      guid      = board.guid
      permalink = board.permalink
      json      = board.json
    }
  }
}
