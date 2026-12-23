# Changelog

All notable changes to c3x are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the project
uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `c3x comment <forge> --estimate-file` posts estimates saved with
  `c3x estimate --format json` instead of estimating `--path`. The flag
  is repeatable and accepts globs; several files become one comment with
  a combined total, a row per project and a collapsible breakdown per
  project. Files are never merged into one cost list, so the same
  resource address in two directories is reported twice, not once. A
  body too long to post falls back to the per-project totals.
- When the saved estimates came from plan JSONs, the combined comment
  reports the cost change instead: the total increase or decrease, a
  Baseline / New / Change row per project, and in each project's section
  its added, modified and removed resources ahead of the full
  per-resource breakdown. To make that possible, the JSON output
  of `c3x estimate` on a plan JSON now includes a `baseline` object (the
  prior state's total and per-resource subtotals) and an `action` on each
  cost (`create`, `update`, `delete`, `no-op`).
- `c3x estimate --project-name`, and a `project` field in the JSON
  output (default: the `--path` value), which labels each section of a
  combined comment.

### Fixed

- Caveats are kept when a saved estimate JSON is read back. They were
  dropped on load before.

## [0.3.21] - 2026-10-23

### Security

- Release binaries are built with Go 1.27.3, which fixes GO-2026-6809:
  `crypto/x509` trusted compromised intermediate certificates when
  verifying TLS connections (pricing API, module and catalog downloads).
  CI and the release workflow now pin the exact Go version, so a runner's
  cached older patch release can't be used.

### Fixed

- Module outputs are now evaluated (#116). An expression reading
  `module.<name>.<output>` never resolved: a `count` or `for_each` built
  from one dropped the block, and an attribute set from one was priced at
  the catalog default. Each module call is now resolved before the
  resources that read it, its `output` blocks are evaluated in its own
  scope, and the values are in scope for module inputs, locals and
  resources, including `module.x[0].out` under `count`,
  `module.x["key"].out` under `for_each`, and outputs passed up through
  nested modules. Outputs in `.tf.json` files are read too.

- Homebrew: the cask now clears the quarantine flag after install. Homebrew
  quarantines what a cask downloads, and macOS killed the un-notarized
  binary on launch (exit 137), so `brew install c3xdev/tap/c3x` gave a c3x
  that would not start. The published cask was fixed for 0.3.20 directly.

## [0.3.20] - 2026-10-16

### Security

- Release binaries are built with Go 1.27.2 (0.3.19 used 1.27.1, which has
  `net/http`, `crypto/tls` and HTTP/2 vulnerabilities), and
  `golang.org/x/text` is v0.39.0: v0.38.0 could loop forever on invalid
  input reachable from HCL templates in Terragrunt files (GO-2026-5970).

### Added

- `c3x usage sync` fills `c3x-usage.synced.yml` from your AWS account's
  metrics, so usage-driven lines are no longer $0 for lack of a hand-written
  usage file. It is separate from `c3x pricing sync`, which fetches prices;
  this fetches quantities. The first resource is S3 storage
  (`standard_storage_gb`, from CloudWatch `BucketSizeBytes`); S3 requests,
  Lambda, NAT, CloudFront and GCP follow (ROADMAP K). Real bucket names come
  from `--state` (`terraform show -json`), else a literal in configuration;
  anything unresolved is skipped and listed, never guessed. Only this
  command uses cloud credentials, read-only, and it refuses to run in
  untrusted-input mode. It writes only the generated file and never touches
  your hand-written one. `c3x doctor` checks AWS credentials once a synced
  file is in use. (#97, design in #99)
- Usage: a second, generated usage file. `synced_usage_path` in
  `.c3x.toml` (or `C3X_SYNCED_USAGE_PATH`; default `c3x-usage.synced.yml`
  next to `.c3x.toml` when that file exists) is applied under the
  hand-written `usage_path`, which wins per resource and per key. Extra
  top-level keys in the file (`synced`, `series`, `errors`) are ignored, so
  older versions read it too.
- Parser: `parser.ParseState` reads a Terraform state document
  (`terraform show -json` with no plan argument), so resources carry the
  identifiers state records, such as a bucket's real name. It is the
  groundwork for `c3x usage sync` (#97); no command uses it yet. A plan or
  a raw `terraform.tfstate` is rejected with an error rather than parsed to
  nothing, and deposed objects are skipped so an address is one resource.
- Catalog: `aws_keyspaces_table`, `aws_s3tables_table_bucket`,
  `aws_cloudfront_function`, `aws_ec2_transit_gateway_peering_attachment`
  and `aws_ami_copy` are priced, and 17 more AWS kinds are recognised as
  free. Contributed by @juan-vg in c3x-pricing-api#71.

### Fixed

- Transit gateways were never priced: the catalog entry was keyed on
  `aws_transit_gateway`, which is not a Terraform resource type. It is
  now `aws_ec2_transit_gateway`.

## [0.3.19] - 2026-09-29

### Changed

- Resources inside modules are shown by their Terraform address,
  `module.tier["web"].aws_instance.this[0]`, in every output format and
  PR comment. They read `aws_instance.module.tier["web"].this[0]`, a form
  Terraform does not accept. Resources outside modules look the same as
  before. In `--format json`, the `resource` field changes accordingly;
  `kind` and `name` do not.

### Fixed

- Usage-file keys written as Terraform addresses
  (`module.frontend.aws_instance.web`), as the usage docs describe, now
  match; they were reported as unmatched and their usage ignored. Keys in
  the old form still match, with a warning suggesting the new key; if a
  file has both, the Terraform address wins.
- `--what-if` accepts Terraform addresses
  (`module.web.aws_instance.this[0].instance_type=m7i.large`), including
  for_each keys that contain dots. The old form still works, with a
  warning.

Saved baselines are unaffected: diffs match resources on kind and name,
so a baseline written by an earlier version still diffs cleanly.

## [0.3.18] - 2026-09-29

### Fixed

- The caveat summary in markdown output and PR comments names the kinds
  of assumption the estimate actually has ("an assumed instance count",
  "a price from another region", …). It always listed the same three
  examples, even when none of them applied.

## [0.3.17] - 2026-09-29

### Added

- `assumed_count` caveat. When a resource's `count` or `for_each`, or
  that of the module it sits in, is computed from a data source c3x
  gives a placeholder (`data.aws_availability_zones` is three zones in
  the provider's region), each priced instance now carries a caveat
  naming the value assumed: "instance count assumes
  data.aws_availability_zones.available.names = [us-east-1a, us-east-1b,
  us-east-1c]; price a plan JSON for exact counts". It shows in every
  output format and the PR comment, counts toward `caveat_count`, and
  fails `--strict` (exit 3). Free resources don't get it. The stderr
  warning that used to say this is now a debug line; a `dynamic` block
  whose for_each rests on a placeholder still warns.

## [0.3.16] - 2026-09-29

### Fixed

- CloudFormation: numbers and booleans written as strings, which
  CloudFormation accepts (`AllocatedStorage: "250"`, `MultiAZ: "true"`,
  a `Type: Number` parameter, a `--var` override), no longer fail the
  estimate with "expected number, got string" or "Call using string as
  type bool". The parser converts strings that read back identically
  ("250", "16.4", "true"); "8.0" or "007" keep their spelling. A
  quantity expression that yields a numeric string also evaluates as
  that number.
- CloudFormation: `--path` pointing at a directory that holds templates
  and no `.tf`/`.tofu` files estimates those templates (`.yaml`, `.yml`,
  `.json`, `.template` files with a `Resources` section that declares
  `AWSTemplateFormatVersion` or `AWS::` types). It failed with "no .tf,
  .tf.json, .tofu or .tofu.json files found". Directories with Terraform
  files are read as before.
- CloudFormation: EC2 `BlockDeviceMappings` EBS volumes are priced. The
  mapping on the root device name (`/dev/xvda`, `/dev/sda1`) becomes the
  root volume and the others additional EBS volumes, as for Terraform's
  `root_block_device` / `ebs_block_device`. Lambda `Architectures` and
  `EphemeralStorage.Size` are read too.
- `aws_lambda_function` with `architectures = ["arm64"]` is priced at the
  Arm (Graviton) duration rate, $0.0000133334 per GB-second in us-east-1
  instead of the x86 $0.0000166667; provisioned concurrency likewise.
- Azure virtual machines, scale sets, AKS node pools and Batch pools look
  the size up by `armSkuName`. B-series sizes such as Standard_B2s and
  Standard_B2s_v2, and most other series outside Dsv5/Esv5-style names,
  had no price.
- `google_sql_database_instance` is priced at its region's rates. Only
  the "in Americas" SKUs were asked for, so other regions (europe-west3,
  asia-southeast1, us-east4, ...) were quoted us-central1 prices with a
  region-fallback caveat. Catalog expressions can now read the region a
  resource is priced in as `region` when the resource does not set that
  attribute itself.
- `c3x pricing sync` fetched only the first 1,000 products of each
  service and region, so `c3x estimate --offline` priced most resources
  from the stub ($0 for an m5.xlarge). The enumerator treated a page
  shorter than it asked for as the last page and stepped the offset by
  the requested size; since the pricing API began capping requests at
  1,000 products, every page came back short. It now advances by the rows
  returned and stops only on an empty page. A synced us-east-1 AWS cache
  went from 4,455 to 22,364 prices, and offline estimates match live
  ones.

## [0.3.15] - 2026-09-29

### Fixed

- GitHub Action: a pull request that breaks a budget gate now still gets
  its cost comment. The `budget` and `budget-delta` gates, including a
  `budget` or `budget_delta` set in the repository's `.c3x.toml`, ran
  before the comment step and failed the job first, so the comment was
  skipped on exactly the pull requests that needed it. When a comment is
  posted, every gate now runs after it; `strict` already did.
- GitHub Action: the `currency` input now applies to the PR comment and
  the base-branch baseline, not only to the log output. Comments were
  always in USD.
- The budget-delta message puts the sign before the currency symbol:
  `+$2781.48/mo`, not `$+2781.48/mo`.

## [0.3.14] - 2026-09-29

### Changed

- Pull request comments carry the c3x mark in their heading ("C3X cost
  estimate") and a one-line footer saying what produced the numbers and
  linking to how to read them. Both are plain Markdown, so they render on
  GitHub, GitLab, Bitbucket and Azure DevOps.
- GitHub Action: `branded-comments` defaults to `auto`. Comments are
  posted as `c3x-cloud[bot]` when the C3X Cloud app is installed on the
  repository and the workflow grants `permissions: id-token: write`, and
  as `github-actions` otherwise, with a one-line hint instead of a
  warning. Without `id-token: write` no request is made to
  `token.c3x.dev`; `false` never makes one. `true` keeps warning when it
  cannot brand.

## [0.3.13] - 2026-09-29

### Changed

- The GitHub Action's display name is now "C3X Cost Estimation" and its
  description fits the Marketplace's 125-character limit, so it can be
  listed on the GitHub Marketplace from this repository. Workflows still
  use `c3xdev/c3x@v0`; nothing changes for them.

## [0.3.12] - 2026-09-29

### Fixed

- GitHub Action: installing c3x no longer fails with HTTP 403 (#96).
  `version: latest` was resolved with an anonymous GitHub API call,
  limited to 60 an hour per IP and shared by every job on a runner. It
  now uses the job's token through `gh` (or `curl` with the token), and
  falls back to github.com's `/releases/latest` redirect, which is not
  rate limited. Downloads use `gh release download` or retrying `curl`.
  The verified binary is kept in the runner's tool cache, so self-hosted
  runners download each version once, and it is put on `PATH` for the
  rest of the job instead of `sudo install`, so runners without sudo work.

### Fixed

- `google_cloud_run_v2_job` is priced (vCPU- and GiB-seconds per region,
  from usage) instead of being listed as free. Contributed by @asakaxgit
  in c3x-pricing-api#67.
- `azurerm_api_management` prices the tier and unit count in `sku_name`
  and pins the unit meter: `Standard_1` is $686.71/mo (was $100),
  `Premium_3` no longer prices as one Standard unit, `Basic_1` is no
  longer priced as Basic v2, and the v2 tiers are recognised.

## [0.3.11] - 2026-09-28

### Fixed

- GitHub Action: when the base-branch estimate fails, the job now shows
  why. It prints a warning with c3x's error and the full output in a
  collapsed group; before, the output was discarded and only "base-branch
  estimate failed" was printed (#93). Three cases that used to "fail" now
  work:
  - an absolute `path` (`${{ github.workspace }}/infra`) is resolved
    against the base-branch checkout;
  - a directory that is new in the pull request gets a $0 baseline, so
    the comment shows everything as added;
  - a plan JSON, which has no base-branch copy, is no longer reported as
    a failure: the delta comes from the plan's own prior state.
- The Action's `v0` tag now follows each stable release. It had stayed
  on a July commit, so `c3xdev/c3x@v0` ran an old `action.yml` without
  binary checksum verification, the `strict` and `untrusted` inputs, or
  the fixes above. The c3x binary it installs was already the latest.

## [0.3.10] - 2026-09-24

This release is about the accuracy of the numbers. Estimates for any
region other than us-east-1 / eastus / us-central1 change, most Azure
estimates change (they were all priced in eastus), and several catalog
entries that were far off are corrected. Compare a few totals before and
after upgrading.

The catalog corrections are served to every c3x version by the pricing
API, so they apply once pricing.c3x.dev is updated, with or without
upgrading the CLI. The region, parser and config fixes need this CLI, as
does reading Aurora Serverless v2 capacity and Cosmos DB account regions
from the parent resource.

### Fixed: catalog prices

- Catalog lines that priced at $0 with a `no_price` caveat in every
  region, because their price lookup matched no product, now price from
  the right product:
  - `aws_cloudwatch_log_group`: ingestion and Logs Insights filtered on
    a `group` value that does not exist; they now pin the usagetype
    ($0.50/GB Standard and $0.25/GB Infrequent Access ingestion,
    $0.005/GB scanned in us-east-1). The fixture goes from $1.50 to
    $6.51.
  - `aws_dms_replication_instance`: storage filtered on a
    `deploymentOption` attribute that storage rows lack. It now bills
    only storage above the included 50 GB (T classes) or 100 GB (C and
    R classes), at $0.115/GB-month single-AZ. Fixture: $19.33.
  - `aws_kinesis_stream`: PUT payload units used the wrong group name,
    and the per-unit rate was applied per million units. Now $0.014 per
    million. Fixture: $21.91.
  - `aws_kms_key`: the $1/month key fee filtered on a usagetype the data
    does not carry (it embeds the full region code). Fixture: $3 to $4.
  - `aws_mq_broker`: storage filtered on a missing `storageMedia`
    attribute; it now picks EFS ($0.30/GB-month, the ActiveMQ default),
    ActiveMQ EBS or RabbitMQ ($0.10) by usagetype. Fixture: $25.74.
  - `aws_opensearch_domain`: EBS storage queried a product family that
    does not exist; it now uses "Amazon OpenSearch Service Volume"
    ($0.122/GB-month gp3). Fixture: $27.50.
  - `azurerm_firewall`: data processed ($0.016/GB Standard) is priced,
    and the deployment fee is now live instead of an inline $1.25/hour,
    both by `sku_tier`. Fixture: $914.10.
- `azurerm_service_plan` tells Linux from Windows plans by `os_type`.
  Both share a skuName, and a Linux Premium v3 plan was priced at the
  Windows rate. A Windows Basic, Standard or Premium (v1) plan has no
  price until the pricing API ingests Azure's non-primary regional
  meters.
- Catalog pricing corrections. Each was checked against the vendor's
  published price and the live pricing API, and its fixture now holds the
  vendor's number:
  - `aws_msk_cluster` priced every cluster as kafka.m5.large and its
    broker storage at $0. It now prices `broker_node_group_info`
    `instance_type` and the per-broker EBS volume: 3 x kafka.m5.4xlarge
    with 1,000 GB each goes from $459.90 to $3,979.20/mo.
  - `azurerm_mssql_database` keyed on a `vcores` attribute the resource
    does not have, so every database was 2-vCore General Purpose. It now
    parses `sku_name` (GP/BC/HS, hardware family, vCores; serverless
    `GP_S_`/`HS_S_`; DTU `Basic`, `S*`, `P*`) and adds the SQL license
    unless `license_type = "BasePrice"`: `BC_Gen5_8` goes from $225.92 to
    $3,975.90/mo.
  - `azurerm_kubernetes_cluster` priced the Standard tier at the
    Premium/LTS rate ($0.60/hr, $438/mo); Standard is $0.10/hr ($73/mo).
    The Premium tier, previously unpriced, is now $438/mo.
  - `aws_rds_cluster_instance` with `instance_class = "db.serverless"`
    (Aurora Serverless v2) was $0. It now prices ACU-hours at the
    cluster's `serverlessv2_scaling_configuration.min_capacity` (0.5 ACU
    if not visible), or `monthly_acu_hours` from a usage file.
  - Cosmos DB throughput was never priced: the databases and containers
    that carry it were listed as free. `azurerm_cosmosdb_sql_database`,
    `_sql_container`, `_mongo_database`, `_mongo_collection`,
    `_cassandra_keyspace`, `_cassandra_table`, `_gremlin_database`,
    `_gremlin_graph` and `azurerm_cosmosdb_table` now price `throughput`
    and `autoscale_settings.max_throughput` (at max unless usage is given)
    per account region, at the multi-region-write rate when the account
    has it. `azurerm_cosmosdb_account` prices serverless request units and
    per-region storage from usage, and always reports its usage lines.
  - `google_cloud_run_v2_service` was skipped unless usage was supplied.
    It now always reports its vCPU, memory and request lines and prices
    minimum instances from `template.scaling.min_instance_count` and the
    container's `resources.limits`.
  - `azurerm_storage_account` priced every account as Hot LRS. It now
    follows `account_replication_type` (LRS, ZRS, GRS, RAGRS, GZRS,
    RAGZRS), `access_tier`, `account_tier = "Premium"` and
    `is_hns_enabled`: 100 GB Hot GRS goes from $2.10 to $4.58/mo.
  - `azurerm_linux_virtual_machine` / `azurerm_windows_virtual_machine`
    OS disks were only priced when `os_disk.disk_size_gb` was set. They are
    now priced by `storage_account_type` and size (30 GiB Linux / 127 GiB
    Windows image size when unset), across the full P/E/S tier ladder and
    ZRS. `azurerm_managed_disk`, which was always priced as E10, uses the
    same ladder.

### Fixed: regional pricing

- AWS usagetypes that carry no prefix in us-east-1 (`Aurora:ServerlessV2Usage`,
  `LoadBalancerUsage`) are localized too: other regions prefix them
  (`EU-Aurora:ServerlessV2Usage`). ALB, ElastiCache, DocumentDB, Aurora
  Serverless v2, Glacier, EBS snapshots and others now price in their own
  region instead of falling back to us-east-1; across all AWS fixtures in
  eu-west-1 and sa-east-1, fallback lines went from 35 to 7 with no change
  in us-east-1. If the prefixed form misses, the original query is tried
  in the resource's own region before falling back.
- Azure resources are priced in their own `location`. Azure has no
  provider-level region, and the resource's `location` was never read, so
  every Azure resource was priced in eastus, from a directory and from a
  plan JSON alike. A Standard_D4s_v5 VM in westeurope showed $140.16/mo
  instead of $167.90. GCP resources are likewise priced in their own
  `region`, or the region of their `zone` (europe-west4-b → europe-west4),
  and AWS resources honour a per-resource `region` (AWS provider v6).
- A resource with no region of its own, and no `--region` for its
  provider, is priced in that provider's reference region (us-east-1,
  eastus, us-central1). The single default (us-east-1 unless set) used to
  be sent to Azure and GCP lookups too, which matched nothing and fell
  back with a caveat naming an AWS region.
- AWS resources priced by usagetype now use the region's own rate. The
  catalog writes usagetypes for us-east-1 (`USE1-AmazonEKS-Hours`), so
  every other region missed and was quoted at the us-east-1 rate, marked
  `region_fallback`. The lookup now tries the region's prefix first
  (`EU-` in eu-west-1, `SAE1-` in sa-east-1, taken from the pricing data)
  and falls back as before only when that misses. Across the 31 affected
  resource kinds, fallback lines in eu-west-1, ap-southeast-1 and
  sa-east-1 dropped from 117 to 13, and regional prices changed where
  AWS's do: MSK in sa-east-1 is $733.65/mo against $459.90 in us-east-1.

### Fixed: Terraform / OpenTofu evaluation

- A single `.tf.json` or `.tofu.json` file passed as `--path` is parsed as
  configuration; it was sent to the plan-JSON parser and priced nothing.
- Module `count` and `for_each` are honoured. A module with
  `count = 0` was still priced and a `for_each` over three items was
  priced once. Each instance is now parsed with `count.index` /
  `each.key` / `each.value` in scope and addressed `module.web[0].…` /
  `module.web["a"].…`; every instance counts against the parse limits.
- `dynamic` blocks are expanded (iterator, `content`, nested
  dynamic blocks) into the same shape as the equivalent literal blocks.
  They used to surface as an attribute named `dynamic`, so volumes and
  the like declared through them were not priced.
- Override files (`override.tf`, `*_override.tf`, and their
  `.tofu` and JSON forms) are merged into the blocks they override with
  Terraform's rules, instead of pricing the overridden resource twice.
- `.tf.json` and `.tofu.json` files in a directory are read. They were
  ignored entirely. Constructs that can't be represented are skipped
  with a warning naming the file and key.
- Common data sources have placeholders, so the
  one-NAT-gateway-per-AZ pattern (`count =
  length(data.aws_availability_zones.available.names)`) no longer drops
  the resource: `aws_availability_zones` (three zones in the provider's
  region), `aws_region`, `aws_caller_identity`, `aws_partition`,
  `google_client_config`, `google_compute_zones`, `google_project`,
  `azurerm_client_config` and `azurerm_subscription`. A resource whose
  count or for_each depends on a placeholder is logged as a warning
  naming the value assumed; an attribute computed from one stays
  unresolved (`unresolved_attribute` where the price reads it).
- A reference to another resource's attribute in the same
  module (`instance_type = aws_instance.base.instance_type`) resolves
  when that attribute is a literal.
- Attribute inheritance follows a parent referenced through an
  expression the parser cannot evaluate (`cluster_identifier =
  aws_rds_cluster.main.id`) when exactly one candidate parent exists, so
  Aurora's `storage_type` now reaches its instances in that common form.

### Fixed: configuration, CloudFormation and the GitHub Action

- `budget`, `budget_delta` and `usage_path` in `.c3x.toml` now take
  effect. They were documented, but only the `--budget`,
  `--budget-delta` and `--usage` flags were read. An explicit
  `--budget 0` switches a configured gate off. A relative `usage_path`
  is taken relative to the `.c3x.toml` that sets it. The usage file now
  applies to `diff`, `comment`, `top` and `policy` too, so the two sides
  of a delta are priced with the same usage as the baseline.
- CloudFormation's `AWS::Region` pseudo parameter now follows `--region`
  (or `region` in config); it was always `us-east-1`. Pricing already
  used the configured region; values built from `AWS::Region`, such as
  `!Sub "${AWS::Region}a"`, did not.
- The GitHub Action's base-branch baseline passes `--budget 0`, so a base
  branch already over a configured budget still produces a baseline.
- `budget-delta` in the GitHub Action was silently skipped when `path`
  was a plan JSON. The plan is generated in CI, so the base branch has
  no copy to estimate, and the gate only ran with a base-branch
  baseline. `c3x diff` now accepts a plan JSON without `--baseline`,
  using the plan's prior state (all of the plan's cost counts as the
  increase when nothing existed before), and the Action falls back to
  that. When no baseline can be computed at all, the Action now warns
  instead of skipping the gate silently.

### Removed

- The `resources_path` and `verbosity` config keys, which were never read
  (use `-v` for verbosity). c3x now warns about unrecognised keys in
  `.c3x.toml` instead of silently ignoring them.

## [0.3.9] - 2026-09-24

### Added

- Caveats: every part of an estimate that rests on an assumption is now
  marked, on the line and in the total, in text, markdown, JSON and PR
  comments. A cost tool's failure mode is a confident wrong number, and
  these used to render exactly like accurate lines:
  - `region_fallback`: no price for the resource's region, so the
    reference region's rate was quoted (ALB, Fargate and ElastiCache in
    sa-east-1 were showing us-east-1 prices unmarked).
  - `no_price`: the lookup matched nothing, so a non-free resource was $0.
  - `usage_not_provided`: a usage-driven line (NAT data processed, LCUs,
    requests) was $0 because no usage was given.
  - `unresolved_attribute`: an attribute the price reads could not be
    evaluated statically, so a catalog default was used. It is reported
    only when the kind's pricing actually reads that attribute.
  - `stale_price`: a cached price past its freshness window, used
    because the pricing API was unreachable.
- `--strict` on `estimate`, `diff` and every `comment` forge fails the run
  with exit code 3 (a budget breach stays 1) when there are caveats;
  `comment` posts first so reviewers see them. JSON output gains
  `caveat_count` and per-line and per-resource `caveats`. The GitHub
  Action gains a `strict` input.

- `file()`, `templatefile()`, `fileset()`, `fileexists()`, `filebase64()`,
  the `file*sha*`/`filemd5` hashes and `abspath()`, behind a new opt-in:
  `--allow-file-functions` or `C3X_ALLOW_FILE_FUNCTIONS=true`. Configs that
  load settings from files (`yamldecode(file("${path.module}/fleet.yaml"))`
  feeding a `for_each`) are priced instead of dropped; one such project
  went from $23.03 to $815.52. Reads are confined to the project
  directory, with symlinks resolved first, and capped at 4 MiB.
- `path.module`, `path.root` and `path.cwd`, with Terraform's semantics.
- `basename()` and `dirname()`, which are always available.

### Security

- File functions are off by default, because on a pull request from a
  fork the configuration is untrusted and a read, even one confined to
  the checkout, could leak a credential an earlier CI step wrote there
  through the posted costs. The opt-in is read only from sources the
  runner controls (flag, environment, user config), never from the
  project's `.c3x.toml`, which a pull request can edit, and untrusted-input
  mode (`no_remote_modules`) always turns it off. The existing invariant
  that a default parse reads no files is unchanged.
- In untrusted-input mode the project's `.c3x.toml` can no longer redirect
  pricing, credentials or file access. A pull request from a fork could
  set `pricing.endpoint` there and receive `C3X_PRICING_TOKEN` along with
  every price lookup, and could answer them with fake prices to pass a
  budget gate; `cache_path`, `resources_path` and `offline` were open the
  same way. Only presentation and gating keys are honoured in that mode,
  a usage file must sit inside the project, and the project can turn
  untrusted mode on but never off. Trusted parses are unchanged.
- Parses are bounded: 10,000 instances per resource, 200,000 resources,
  5,000 module expansions and two minutes per parse, with `range()`
  capped at 1,024 elements as in Terraform and `base64gunzip` at 16 MiB.
  `count = 1000000000` used to grow past 6 GB, and four self-sourcing
  modules expanded 4^10 times. The limits are checked between
  resources and modules; one expression (nested comprehensions) still
  runs to completion, so a service parsing untrusted input should also
  apply container memory, CPU and time limits. The README says so.
- Untrusted input may not source local modules from outside the scanned
  directory, whether through `../` or a committed `modules.json`.
- Module fetching: requests time out, archive downloads are capped, and
  git may only use https, ssh and git transports, which rules out
  `file://` and command-running remote helpers such as `ext::`. A source
  needing credentials fails instead of waiting on a prompt.
- The GitHub Action verifies the downloaded binary against the release's
  `checksums.txt`, enables untrusted-input mode for pull requests from
  forks (new `untrusted` input, default `auto`), and passes inputs to its
  scripts through the environment rather than interpolating them.
- `no_remote_modules` is now enforced by every command. Only `estimate`
  honoured it: `diff`, `recommend` and the plan-aware path behind
  `comment` would still fetch remote modules with it set in config or the
  environment.

### Fixed

- Stub prices were labelled `live`: the calculator stamped "live" on
  any line that called `price()`, whatever the lookup reported. Lines now
  carry the source the lookup actually returned.
- A pricing-API outage no longer fails every estimate once the cache
  expires: an expired price is served, marked stale, when the API cannot
  be reached.
- $0 results are cached for an hour instead of seven days, so a wrong $0
  does not persist on a user's machine after the data is fixed.
- The price cache is versioned, so entries written without the new source
  markers are re-fetched online. Offline caches from `c3x pricing sync`
  keep working after upgrade.

- `length()` accepts strings and objects, as Terraform's does.
  `length("abc")` and `length({ a = 1 })` failed, leaving the values that
  depend on them unresolved.

### Changed

- The README no longer says c3x is safe on untrusted input without
  qualification; it describes untrusted-input mode and what it guarantees.

## [0.3.8] - 2026-09-24

### Added

- OpenTofu support. `.tofu` files are read alongside `.tf`, and a
  `.tofu` file shadows the `.tf` file of the same name, as OpenTofu
  does, so a project carrying both is not double-counted; a single
  `.tofu` file can be passed to `--path`. OpenTofu 1.9 provider
  `for_each` is supported: `provider = aws.by_region[each.key]` prices
  each instance in its own provider instance's region. Verified against
  OpenTofu 1.12.6.
- Terraform and OpenTofu functions the evaluator lacked: `one`, `sum`,
  `alltrue`, `anytrue`, `startswith`, `endswith`, `strcontains`,
  `templatestring`, `chunklist`, `sensitive`, `nonsensitive`,
  `issensitive`, `base64encode`/`decode`, `base64gzip`, `urlencode`,
  `yamldecode`/`encode`, `md5`, `sha1`, `sha256`, `sha512`,
  `base64sha256`/`512`, `cidrhost`, `cidrnetmask`, `cidrsubnet`,
  `cidrsubnets`, and OpenTofu's `cidrcontains`, `urldecode` and
  `base64gunzip`. An unknown function was silent where it hurt: in an
  attribute it priced the catalog default (`templatestring` in an
  `instance_type` came out as a t3.micro), and in a local it dropped
  every resource reading it (a `cidrsubnet` in a `for_each` local
  removed three NAT gateways from an estimate).
- A warning naming the function and location when a configuration calls
  one c3x still does not implement (the filesystem functions such as
  `file` and `templatefile`, `timestamp`, `uuid`), instead of a silently
  wrong estimate.

### Fixed

- Resources on an aliased provider are priced in that provider's
  region. Every resource used to take the region of the first provider
  block, so a default `us-east-1` provider plus an `aws.eu` alias priced
  both halves at us-east-1 rates. Module `providers = { aws = aws.eu }`
  mappings are honoured as well.
- Plan JSON: each resource is priced in the region the plan resolved
  for it (the `region` attribute AWS provider v6 and Google resources
  carry), falling back to the configuration default when absent.
- Plan JSON: `count` and `for_each` instances keep their keys, so
  `web["a"]` and `web["b"]` are no longer both named `web`. Diffs pair
  resources by name, so every instance was compared against the first
  one: a PR comment for a plan downsizing `web["b"]` listed both
  instances as unchanged while its total showed the saving. Names now
  also match what the `.tf` parser produces.
  The same loss affected `c3x top --format targets` since it shipped in
  v0.3.5: from a plan JSON, the most expensive instance of a `for_each`
  resource was emitted as `-target=aws_instance.web`, which covers every
  instance, instead of `-target=aws_instance.web["b"]`. Reading a `.tf`
  directory was not affected.

### Changed

- Resource names from plan JSON now include the instance key. A
  baseline saved from a plan by an earlier version will show those
  resources as removed and re-added on the first diff against a new
  one; re-save the baseline to clear it.

## [0.3.7] - 2026-09-23

### Fixed

- Aurora I/O-Optimized clusters now price their instances at the
  I/O-Optimized rate. `storage_type` is declared on `aws_rds_cluster`
  while the hours are billed on `aws_rds_cluster_instance`, so the
  parser copies declared attributes from a parent resource onto the
  child billed for them, before pricing. Flipping a cluster to
  `aurora-iopt1` moves the instance from $0.26 to $0.338 per hour and
  storage from $0.10 to $0.225 per GB-month. (#68)

### Changed

- `linked()` and the cross-resource expression context added in 0.3.6
  are removed. The catalog is fetched remote-first, so an expression
  calling a function an older engine lacks breaks that client, and
  gating it behind a schema bump is worse: a client that rejects the
  bundle falls back to its own embedded catalog, which for <= 0.3.5
  still overcharges Aurora. The capability belongs in the client, where
  an older release simply does not benefit instead of breaking. Both
  catalog copies are byte identical again.

## [0.3.6] - 2026-09-22

### Fixed

- Aurora clusters were priced at the I/O-Optimized rate whether or not
  they used it. Aurora publishes two instance SKUs per class that share
  `instanceType`, `databaseEngine` and `deploymentOption`, which was all
  the mapping filtered on, so both matched and the max-non-zero picker
  took the dearer one. A `db.r6g.large` priced at $246.74/mo instead of
  $189.80, a roughly 30% overcharge on Aurora Standard, and switching to
  `aurora-iopt1` appeared to cost nothing because the premium was
  already being charged. The instance now discriminates on the `storage`
  attribute, and cluster storage follows `storage_type`. (#68)
- Aurora I/O was priced at zero everywhere except us-east-1: the
  `usagetype` filter pinned `Aurora:StorageIOUsage`, but upstream that
  value carries a region prefix (`EU-Aurora:StorageIOUsage`), so it
  matched nothing. The pin is gone; `group` already narrows the meter.
- Aurora I/O is no longer billed on clusters using `aurora-iopt1`, where
  it is included in the storage rate.

### Added

- `linked(kind, join_attr, wanted_attr)` in catalog expressions: reads an
  attribute from a related resource, joined on an attribute the two
  share. It exists because some costs are decided elsewhere than where
  they are billed, as with Aurora, where `storage_type` is declared on
  `aws_rds_cluster` but the hours are billed on
  `aws_rds_cluster_instance`. Returns "" when nothing matches, so
  expressions fall back with `default()` instead of failing on
  unresolved HCL references. Used by the embedded catalog; the copy
  served from pricing.c3x.dev keeps the compatible form until a catalog
  schema bump lets older clients fall back safely.

### Fixed

- `go install github.com/c3xdev/c3x/cmd/c3x@latest` installed v1.0.2,
  old code from the pre-relaunch lineage, instead of the current
  release. Those versions stayed in the module proxy after their tags
  were removed (proxy content is immutable), and the go command resolves
  `@latest` to the highest release version. `go.mod` now retracts
  v1.0.0 through v1.0.3, published as v1.0.3 because retractions are
  only read from the go.mod of the highest version. v1.0.3 retracts
  itself too, so `@latest` falls back to the 0.x line.

## [0.3.5] - 2026-09-21

### Added

- `c3x top`: ranks the resources in an estimate by monthly cost, highest
  first. `--format targets` emits `-target=<address>` flags so CI can
  feed the costliest resources straight into a destroy, the motivating
  case being scheduled teardown of expensive development environments:
  `tofu destroy $(c3x top --limit 5 --format targets)`. Also renders a
  ranked table (`text`, with each resource's share of the total) and
  `json`. Addresses are canonical Terraform addresses, so resources
  inside modules target correctly; free resources are never listed.
  c3x only prints the list, it never destroys anything. (#64)
- `domain.Reference.TerraformAddress()` builds the canonical Terraform
  address for a reference (`module.frontend.aws_instance.web`), which
  `Label()` does not: the parsers store the module path in `Name` with
  the kind stripped, so the kind has to be spliced back in ahead of the
  final segment. Handles nested modules and `for_each` keys containing
  dots.

## [0.3.4] - 2026-09-18

### Fixed

- Plan-aware diff (`c3x comment` on a plan JSON with no `--baseline`): a
  resource scheduled for pure deletion now renders as a Removed (🔴) row
  and no longer inflates the absolute New / Baseline totals. It was being
  appended to the post-apply set (correct for the single-estimate
  `--show-delta` view) and leaking into the two-estimate diff, where it
  matched itself and was misclassified as Unchanged. The diff's current
  side now parses post-apply-only. The headline dollar change was already
  correct (the cost cancelled in the subtraction). (#62)

## [0.3.3] - 2026-09-17

### Added

- `c3x comment <forge>` now derives the cost delta straight from a
  Terraform plan JSON when no `--baseline` is supplied: a plan already
  carries both sides of every change (`resource_changes[].change.before`
  and the post-apply state), so c3x prices both from the single plan file
  and renders the old/new/change summary with no baseline file and no
  base-branch checkout. Falls back to the absolute estimate for a `.tf`
  directory or a greenfield (all-create) plan; an explicit `--baseline`
  still overrides. Works with exactly what CI already passes
  (`--path=<terraform show -json output>`), no new flags. (#60)

## [0.3.2] - 2026-09-17

### Added

- `c3x comment <forge>` gained `--expand` (all forges): opt out of the
  new collapsible layout and post the full breakdown always-expanded,
  for anyone who preferred the flat comment body. (#55)

### Fixed

- `c3x comment <forge>` now posts the collapsible summary+details
  layout by default: a one-line summary with the per-resource breakdown
  tucked into a `<details>` block, restoring the pre-rewrite comment
  format. With `--baseline`, the summary leads with the dollar change —
  "Monthly cost increased by $144.00 (+16.1%) 📈" plus a
  baseline/new/change table — so financial approvers see the delta
  first; without a baseline it shows the monthly total. Long estimates
  no longer flood the MR/PR discussion thread. The doc comments that
  described this layout are now accurate — the layer was previously
  unimplemented. `c3x estimate --format markdown` is unchanged (flat,
  always-expanded), and `--expand` restores the flat body on the
  comment command. (#55)

## [0.3.1] - 2026-09-16

### Added

- `--pricing-token` flag on `estimate`, `diff`, `recommend`, and
  `pricing sync`, as a CLI alternative to `$C3X_PRICING_TOKEN` /
  `pricing.token` for authenticating to a self-hosted pricing API. The
  flag takes precedence over the env var.

## [0.3.0] - 2026-09-16

### Added

- `c3x comment <forge>` gained `--comment-tag` (all forges): namespaces
  the comment marker so multiple runs on one PR/MR (one per environment
  or Terraform directory in a monorepo) keep independent comments
  instead of overwriting each other. Falls back to `$C3X_COMMENT_TAG`.
  Restores the pre-rewrite per-directory comment workflow. (#55, #56)
- `c3x comment <forge>` gained `--recreate` (all forges): deletes the
  previous c3x comment and posts a fresh one at the bottom of the
  thread instead of updating it in place, for busy PRs where the newest
  estimate reads better at the bottom. (#55, #56)
- Pricing API authentication: set `C3X_PRICING_TOKEN` (or `pricing.token`
  in config) and c3x sends `Authorization: Bearer <token>` on every
  pricing request, including `c3x pricing sync` and `c3x doctor`. This
  lets the CLI talk to a self-hosted `c3x-pricing-api` that has
  `API_KEY` enabled (the server also accepts `X-Api-Key`). Empty by
  default, so the public endpoint is unaffected. (#55, #56)
- `COMPATIBILITY.md` documents the pre-1.0 stability policy: no silent
  removals of flags, env vars, or config keys, a deprecation cycle for
  any removal, and the criteria for 1.0. Enforced by a CLI-surface
  snapshot test (`TestCLISurface`) that fails CI when a flag is removed
  or renamed without going through the policy.

### Fixed

- CLI estimate tests no longer reach the live pricing API; they run
  with the offline stub, removing a class of CI flakes (context
  deadline exceeded) that had nothing to do with the change under test.

## [0.2.1] - 2026-07-28

### Added

- `--show-delta` flag for `c3x estimate`: shows only resources with
  plan actions (create/update/delete) annotated with `+`/`~`/`-`
  markers, summarizes unchanged resources in a footer, and displays a
  cost delta line. Only meaningful for plan JSON input; warns and falls
  back to the standard view when used with `.tf` files.
- `optional()` type-constraint defaults are now resolved for both root
  and child module variables through Terraform's own `typeexpr` type
  system. Explicit `optional(type, default)` defaults are applied, bare
  `optional(type)` attributes materialize as null, and `map`/`list` of
  `object(...)` wrappers are handled — matching Terraform's runtime
  behavior instead of bespoke, partial extraction.

### Fixed

- Plan parser: `provider_config.expressions` no longer panics on
  array-valued expressions (e.g. azurerm `features` block in
  Terraform 4.x). Uses `json.RawMessage` with graceful skip.
- Registry modules that assign an attribute through an `optional()`
  object input now reflect the real value instead of silently falling
  back to the catalogue default. Previously an input typed
  `map(object({ instance_class = optional(string) }))` left the
  attribute absent, so an expression like
  `try(coalesce(each.value.instance_class, var.cluster_instance_class),
  null)` errored on the missing attribute, `try()` swallowed it to null,
  and the resource priced at the default class — the delta column missed
  the change entirely (e.g. terraform-aws-modules/rds-aurora). (#53)

## [0.1.0] - 2026-06-22

First public release.

### Inputs

- Terraform (`.tf`) parsing — variables, locals, `count`, `for_each`,
  and module resolution (local and registry/git sources).
- Terraform plan JSON.
- Terragrunt (`terragrunt.hcl`) — `terraform.source`, `inputs`,
  `include` walking, and locals resolution.
- CloudFormation templates (YAML and JSON).

### Pricing

- Live pricing from `pricing.c3x.dev`, loaded remote-first: the
  `/catalog` knowledge base, then an on-disk SQLite cache, then an
  embedded snapshot for fully-offline use (`--offline`).
- Declarative TOML catalog with an `expr`-based dimension evaluator.
- `verify_catalog` health harness classifying every kind as
  live / static / free / zero / errored.

### Output

- Per-resource cost breakdowns with monthly totals and multi-currency
  display.
- `c3x diff` against a saved baseline, with budget gates (`--budget`).
- Recommendations: gp2→gp3, EBS right-sizing, non-prod Multi-AZ RDS
  downgrade, idle EIP audit, Azure burstable swap, GCP
  pd-standard→pd-balanced, and cross-resource NAT consolidation with
  net-savings math.
- `--what-if` overrides and usage files for usage-driven dimensions.
- Formats: text, markdown, JSON, JUnit, HTML, CSV, SARIF.
- PR comments for GitHub, GitLab, Bitbucket, and Azure DevOps.
- Rego policy gates (`c3x policy eval`).

### Tooling

- 5-layer configuration (defaults → user → project → env → flags).
- `c3x doctor` pre-flight checks; `c3x pricing` cache inspection.
- Single static binary; Homebrew, Docker (GHCR), and install-script
  distribution.

[0.1.0]: https://github.com/c3xdev/c3x/releases/tag/v0.1.0
