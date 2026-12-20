mock_provider "newrelic" {}

variables {
  newrelic_account_id = 123456
  newrelic_api_key    = "NRAK-TEST-KEY-DO-NOT-USE"
  newrelic_region     = "EU"
  alert_email         = "kpisolkar24@gmail.com"
}

run "boards_render" {
  command = plan

  assert {
    condition     = length(module.dashboards.boards) == 18
    error_message = "Expected 18 boards: 10 prod + 8 dev twins."
  }

  assert {
    condition = (
      [for p in jsondecode(module.dashboards.boards["workers"].json).pages : p.name] ==
      ["Workers", "Logs"]
    )
    error_message = "workers board must have exactly two pages: Workers and Logs."
  }

  assert {
    condition = (
      [for p in jsondecode(module.dashboards.boards["web"].json).pages : p.name] ==
      ["Web", "Logs"]
    )
    error_message = "web board must have exactly two pages: Web and Logs."
  }

  assert {
    condition = (
      [for p in jsondecode(module.dashboards.boards["chats"].json).pages : p.name] ==
      ["Chat Service", "Logs"]
    )
    error_message = "Chats board must have exactly two pages: Chat Service and Logs."
  }

  assert {
    condition = (
      [for p in jsondecode(module.dashboards.boards["scheduler"].json).pages : p.name] ==
      ["Scheduler", "Logs"]
    )
    error_message = "Scheduler board must have exactly two pages: Scheduler and Logs."
  }

  assert {
    condition = (
      [for p in jsondecode(module.dashboards.boards["users"].json).pages : p.name] ==
      ["Users", "Payments", "Logs"]
    )
    error_message = "Users board must have exactly three pages: Users, Payments and Logs."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["users"].json).pages : p if p.name == "Users"]).widgets : w.title] ==
      [
        "RPC/min",
        "Error share",
        "RPC p95 all ops",
        "RPC p99 all ops",
        "Avg cache read latency",
        "Avg cache write latency",
        "Avg DB read latency",
        "Avg DB write latency",
        "DB read ops/min",
        "DB write ops/min",
        "Auth refusals/min",
        "Rate-limit refusals/min",
        "RPC throughput - auth",
        "RPC throughput - session and usage",
        "RPC throughput - worker",
        "RPC throughput - payments",
        "RPC throughput - facades",
        "RPC latency p50/p95/p99",
        "Cache latency read vs write",
        "Datastore latency read vs write",
        "RPC errors by code",
        "Cache operations by result",
        "Datastore operations by result",
        "Downstream duration p50/p95/p99 by service",
        "Auth and rate-limit refusals by reason and scope",
        "Usage charges and limit refusals",
        "Slowest RPCs",
        "Service versions reporting",
      ]
    )
    error_message = "Users board Users page must keep its panel order: gauges four-up, then chart pairs, then full-width tables."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["users"].json).pages : p if p.name == "Payments"]).widgets : w.title] ==
      [
        "Payment events/min",
        "Orphaned/min",
        "Applied/min",
        "Stale + retried/min",
        "Payment outcomes by outcome",
        "Worker RPC throughput by procedure",
        "Worker RPC p95 by procedure",
        "Paddle duration p50/p95/p99",
      ]
    )
    error_message = "Users board Payments page must keep its panel order."
  }

  assert {
    condition = alltrue([
      for p in jsondecode(module.dashboards.boards["users"].json).pages :
      alltrue([for w in p.widgets : w.visualization.id != "viz.area" || w.layout.width == 6])
    ])
    error_message = "Every area chart on the users board must sit in a two-chart row at half width."
  }

  # Twin contract part 1: every dev twin keeps its prod board's pages,
  # page-for-page. Drift here means one side lost coverage.
  assert {
    condition = alltrue([
      for base in ["web", "payment-webhook", "workers", "document-parser", "chats", "inference", "scheduler", "users"] :
      [for p in jsondecode(module.dashboards.boards[base].json).pages : p.name] ==
      [for p in jsondecode(module.dashboards.boards["${base}-dev"].json).pages : p.name]
    ])
    error_message = "Every dev twin must keep the prod board's pages."
  }

  # Twin contract part 2: same panel count on every page of every twin.
  assert {
    condition = alltrue([
      for base in ["web", "payment-webhook", "workers", "document-parser", "chats", "inference", "scheduler", "users"] :
      alltrue([
        for i in range(length(jsondecode(module.dashboards.boards[base].json).pages)) :
        length(jsondecode(module.dashboards.boards[base].json).pages[i].widgets) ==
        length(jsondecode(module.dashboards.boards["${base}-dev"].json).pages[i].widgets)
      ])
    ])
    error_message = "Every dev twin page must keep the prod panel count."
  }

  # Twin contract part 3: same panel coverage, layout order tolerated —
  # document-parser's twin reorders by design; the other four match exactly.
  assert {
    condition = alltrue([
      for base in ["web", "payment-webhook", "workers", "document-parser", "chats", "inference", "scheduler", "users"] :
      alltrue([
        for i in range(length(jsondecode(module.dashboards.boards[base].json).pages)) :
        sort([for w in jsondecode(module.dashboards.boards[base].json).pages[i].widgets : w.title]) ==
        sort([for w in jsondecode(module.dashboards.boards["${base}-dev"].json).pages[i].widgets : trimsuffix(w.title, " (dev)")])
      ])
    ])
    error_message = "Every clean-pair twin must keep the prod panel coverage."
  }

  # Twin contract part 4: web, payment-webhook and chats keep exact panel
  # order with the " (dev)" suffix on twin titles.
  assert {
    condition = alltrue([
      for base in ["web", "payment-webhook", "workers", "chats", "inference", "scheduler", "users"] :
      alltrue([
        for i in range(length(jsondecode(module.dashboards.boards[base].json).pages)) :
        [for w in jsondecode(module.dashboards.boards[base].json).pages[i].widgets : w.title] ==
        [for w in jsondecode(module.dashboards.boards["${base}-dev"].json).pages[i].widgets : trimsuffix(w.title, " (dev)")]
      ])
    ])
    error_message = "web, payment-webhook, workers, chats, inference, scheduler and users twins must keep the prod panel order."
  }

  # A regenerated twin must not silently drop the marker from a panel title.
  assert {
    condition = alltrue([
      for base in ["web", "payment-webhook", "workers", "document-parser", "chats", "inference", "scheduler", "users"] :
      alltrue([
        for p in jsondecode(module.dashboards.boards["${base}-dev"].json).pages :
        alltrue([for w in p.widgets : endswith(w.title, " (dev)")])
      ])
    ])
    error_message = "Every dev twin panel title must end with \" (dev)\"."
  }

  # The web board groups its latency and request-rate panels by path group
  # (chat/analysis, auth/session, accounts, billing, pages) instead of one
  # mixed chart per metric. Each grouped panel must stay, and each must
  # filter on its own path group.
  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["web"].json).pages : p if p.name == "Web"]).widgets : w.title] ==
      [
        "Requests/min",
        "Server error %",
        "API p95 latency",
        "All-ops p99 latency",
        "Latency p50/p95/p99 - Chat/analysis APIs",
        "Latency p50/p95/p99 - Auth/session APIs",
        "Latency p50/p95/p99 - Accounts APIs",
        "Latency p50/p95/p99 - Billing APIs",
        "Latency p50/p95/p99 - Pages",
        "Request rate by path - Chat/analysis APIs",
        "Request rate by path - Auth/session APIs",
        "Request rate by path - Accounts APIs",
        "Request rate by path - Billing APIs",
        "Request rate by path - Pages",
        "Responses by status code",
        "Slowest paths",
        "Service versions reporting",
      ]
    )
    error_message = "Web board Web page must keep the grouped latency and request-rate panels."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["web"].json).pages : p if p.name == "Web"]).widgets : w.rawConfiguration.nrqlQueries[0].query if strcontains(w.title, "Latency p50/p95/p99")] ==
      [
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND `http.route` LIKE '/api/chat%' FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/auth/%' OR `http.route` LIKE '/api/session%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` = '/api/me' OR `http.route` = '/api/usage' OR `http.route` LIKE '/api/linked-accounts%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/subscription%' OR `http.route` LIKE '/api/transactions%' OR `http.route` = '/api/payment-methods') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND `http.route` NOT LIKE '/api/%' FACET http.route TIMESERIES AUTO LIMIT 10",
      ]
    )
    error_message = "The prod grouped latency panels must each filter on their own path group."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["web-dev"].json).pages : p if p.name == "Web"]).widgets : w.rawConfiguration.nrqlQueries[0].query if strcontains(w.title, "Latency p50/p95/p99")] ==
      [
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND `http.route` LIKE '/api/chat%' FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/auth/%' OR `http.route` LIKE '/api/session%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` = '/api/me' OR `http.route` = '/api/usage' OR `http.route` LIKE '/api/linked-accounts%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/subscription%' OR `http.route` LIKE '/api/transactions%' OR `http.route` = '/api/payment-methods') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT percentile(duration.ms, 50, 95, 99) WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND `http.route` NOT LIKE '/api/%' FACET http.route TIMESERIES AUTO LIMIT 10",
      ]
    )
    error_message = "The dev twin's grouped latency panels must filter the dev data."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["web"].json).pages : p if p.name == "Web"]).widgets : w.rawConfiguration.nrqlQueries[0].query if strcontains(w.title, "Request rate by path")] ==
      [
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND `http.route` LIKE '/api/chat%' FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/auth/%' OR `http.route` LIKE '/api/session%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` = '/api/me' OR `http.route` = '/api/usage' OR `http.route` LIKE '/api/linked-accounts%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/subscription%' OR `http.route` LIKE '/api/transactions%' OR `http.route` = '/api/payment-methods') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'prod' AND service.name = 'web' AND span.kind = 'server' AND `http.route` NOT LIKE '/api/%' FACET http.route TIMESERIES AUTO LIMIT 10",
      ]
    )
    error_message = "The prod grouped request-rate panels must each filter on their own path group."
  }

  assert {
    condition = (
      [for w in one([for p in jsondecode(module.dashboards.boards["web-dev"].json).pages : p if p.name == "Web"]).widgets : w.rawConfiguration.nrqlQueries[0].query if strcontains(w.title, "Request rate by path")] ==
      [
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND `http.route` LIKE '/api/chat%' FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/auth/%' OR `http.route` LIKE '/api/session%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` = '/api/me' OR `http.route` = '/api/usage' OR `http.route` LIKE '/api/linked-accounts%') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND (`http.route` LIKE '/api/subscription%' OR `http.route` LIKE '/api/transactions%' OR `http.route` = '/api/payment-methods') FACET http.route TIMESERIES AUTO LIMIT 10",
        "FROM Span SELECT rate(count(*), 1 minute) AS `rpm` WHERE deployment.environment = 'dev' AND service.name = 'web' AND span.kind = 'server' AND `http.route` NOT LIKE '/api/%' FACET http.route TIMESERIES AUTO LIMIT 10",
      ]
    )
    error_message = "The dev twin's grouped request-rate panels must filter the dev data."
  }

  # Log tables need the full width to fit a message column, and the two chart
  # panels sit side by side at half width — the layout every other Logs page
  # already uses.
  assert {
    condition = alltrue([
      for w in one([for p in jsondecode(module.dashboards.boards["web"].json).pages : p if p.name == "Logs"]).widgets :
      w.visualization.id != "viz.table" || w.layout.width == 12
    ])
    error_message = "Every table on the web Logs page must be full width."
  }

  assert {
    condition = (
      { for w in one([for p in jsondecode(module.dashboards.boards["web"].json).pages : p if p.name == "Logs"]).widgets : w.title => [w.layout.column, w.layout.width] if w.visualization.id != "viz.table" } ==
      {
        "Log volume by level" = [1, 6]
        "Errors by message"   = [7, 6]
      }
    )
    error_message = "The web Logs chart panels must sit side by side at half width."
  }
}
