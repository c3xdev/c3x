# Running c3x in Atlantis

Atlantis runs `terraform plan` against PRs and posts the result as
a PR comment. With a small `atlantis.yaml` change, c3x runs after
`plan` to compute the monthly cost delta and post it alongside.

## How it works

Atlantis exposes a "custom workflow" hook that runs arbitrary
commands between or after the built-in `init`, `plan`, `apply`
steps. We wire c3x as a post-plan step:

1. Atlantis runs `terraform plan -out=plan.tfplan`
2. The c3x step runs `terraform show -json plan.tfplan > plan.json`
3. c3x reads `plan.json` (the parser handles plan JSON natively)
4. c3x posts a PR comment via `c3x comment <forge>` — Atlantis
   already has GH/GitLab/Bitbucket creds in the runner env, so the
   c3x comment poster picks them up automatically.

The comment carries c3x's marker (`<!-- c3x-comment:v1 -->`), which
is distinct from Atlantis's own marker — both comments live side by
side on the PR without conflicting. Re-running c3x on the same PR
updates that comment in place.

## Multiple projects in one PR

When one PR touches several Atlantis projects (per environment, or
per Terraform directory in a monorepo), each c3x run would otherwise
find and overwrite the same comment. There are two ways to handle it:
one comment per project, or a single comment covering all of them.

### One comment per project (`--comment-tag`)

Pass `--comment-tag` to namespace the marker so each project keeps its
own comment:

```yaml
        - run: |
            c3x comment gitlab \
              --path $PLANFILE.json \
              --comment-tag "$PROJECT_NAME" \
              --token "$ATLANTIS_GITLAB_TOKEN"
```

Atlantis exposes `$PROJECT_NAME`, `$WORKSPACE`, and `$REPO_REL_DIR`;
any of them (or a combination) makes a good tag — e.g.
`--comment-tag "$WORKSPACE-$REPO_REL_DIR"`. The tag also reads from
`$C3X_COMMENT_TAG` if you'd rather set it in the environment. Each
distinct tag maintains an independent comment on the same MR.

To always post the newest estimate at the bottom of a busy MR rather
than editing the note where it first landed, add `--recreate` (it
deletes the previous c3x comment and posts a fresh one).

### One comment for all projects (`--estimate-file`)

To get a single comment with a combined total, split the work in two:

1. Each project's `plan` saves its estimate to a file with
   `c3x estimate --format json`, in a directory shared by every
   project of the PR.
2. A `post_workflow_hooks` entry, which Atlantis runs once after all
   projects have planned, posts every file in that directory as one
   comment with `c3x comment <forge> --estimate-file`.

This goes in the server-side repo config (`repos.yaml`), because
`post_workflow_hooks` can only be defined there. The example uses
Terragrunt; with plain Terraform, replace the two `terragrunt` steps
with `terraform plan -out=$PLANFILE` and
`terraform show -json $PLANFILE > $SHOWFILE`.

```yaml
repos:
  - id: github.com/acme/infrastructure
    workflow: terragrunt-iac
    post_workflow_hooks:
      - description: Cost Estimation Plan Hook
        commands: plan
        run: |
          # No project of this PR saved an estimate: nothing to post.
          if [ ! -d "/tmp/$BASE_REPO_OWNER-$BASE_REPO_NAME-$PULL_NUM" ]; then
            exit 0
          fi

          c3x comment github \
            --token "$ATLANTIS_GH_TOKEN" \
            --owner "$BASE_REPO_OWNER" --repo "$BASE_REPO_NAME" --pr "$PULL_NUM" \
            --estimate-file "/tmp/$BASE_REPO_OWNER-$BASE_REPO_NAME-$PULL_NUM/*-cost.json"

workflows:
  terragrunt-iac:
    plan:
      steps:
        - env:
            name: REPO_REL_DIR_SANITIZED
            command: 'echo "$REPO_REL_DIR" | tr "/" "-"'
        - env:
            name: COST_ESTIMATION_OUTPUT
            command: 'echo "/tmp/$BASE_REPO_OWNER-$BASE_REPO_NAME-$PULL_NUM/$WORKSPACE-$REPO_REL_DIR_SANITIZED-cost.json"'
        - run: terragrunt plan -out=$PLANFILE
        - run: terragrunt show -json $PLANFILE > $SHOWFILE
        # Save this project's estimate, in a directory per PR and a file
        # per workspace and directory.
        - run: |
            mkdir -p "/tmp/$BASE_REPO_OWNER-$BASE_REPO_NAME-$PULL_NUM"

            c3x estimate --path $SHOWFILE --project-name "$REPO_REL_DIR" --format json > $COST_ESTIMATION_OUTPUT
```

How the pieces fit:

- **One file per project.** The file name is built from the workspace
  and the directory (with `/` turned into `-`), so two projects never
  write to the same file, and a re-plan of a project replaces its own
  file.
- **`--project-name`** is the label the project gets in the comment.
  Without it the label is the `--path` value, here the full path of
  the plan file. If two files carry the same name, the file path is
  appended to tell them apart.
- **No merging.** Each file stays its own section in the comment, so
  resources with the same address in different projects (every
  directory can have its own `aws_instance.web`) are all reported and
  all counted.
- **`--estimate-file`** is repeatable and accepts globs. Quote the
  glob: c3x expands it itself, and a pattern that matches no file is
  an error. The files must share a currency. It cannot be combined
  with `--path`, `--baseline`, `--var`, `--var-file` or `--offline`.
- **The comment shows the change.** `$SHOWFILE` is a plan JSON, so
  each saved estimate also holds the plan's prior state. The comment
  leads with the total change ("Monthly cost increased by $36.50")
  and a Baseline / New / Change row per project, then a collapsible
  section per project with what the plan changed and the full
  per-resource breakdown. A file saved from a `.tf` directory has no
  prior state: it is listed with its full cost and left out of the
  change.
- **Stale files.** The directory outlives a single plan. A project
  that was planned earlier in the PR and is no longer part of it
  leaves its file behind and keeps being counted; remove the
  directory when the PR closes, or the file when a project drops out.
- **A new comment per run.** By default the comment is updated in
  place. Add `--recreate` to delete the previous one and post a fresh
  one at the bottom, or a unique `--comment-tag` (for example
  `"$HEAD_COMMIT"`) to keep the earlier comments as well.

## Configuration

Drop this into your repo's `atlantis.yaml`:

```yaml
version: 3
projects:
  - name: infra
    dir: .
    workflow: with-c3x

workflows:
  with-c3x:
    plan:
      steps:
        - init
        - plan
        - run: terraform show -json $PLANFILE > $PLANFILE.json
        - run: c3x estimate --path $PLANFILE.json --save-baseline /tmp/c3x-current.json
        - run: |
            if [ -n "$BASE_REPO_NAME" ]; then
              # Atlantis sets BASE_REPO_OWNER / BASE_REPO_NAME / PULL_NUM
              c3x comment github \
                --owner "$BASE_REPO_OWNER" \
                --repo "$BASE_REPO_NAME" \
                --pr "$PULL_NUM" \
                --path $PLANFILE.json \
                --token "$ATLANTIS_GH_TOKEN"
            fi
```

If you're on GitLab or Bitbucket, swap `c3x comment github` for the
matching subcommand and the env var Atlantis exposes (e.g.
`ATLANTIS_GITLAB_TOKEN` for GitLab).

## Running with `--budget` as a merge gate

Atlantis honours a non-zero exit from any custom step. To block
merges when a PR adds >$X/month, change the c3x step:

```yaml
        - run: c3x estimate --path $PLANFILE.json --budget 1000
```

c3x exits 1 when the project total exceeds the budget; Atlantis
surfaces the failure in the PR comment, and the merge stays
blocked until the budget passes.

For per-PR delta gating (rather than absolute budget), pair with
a baseline file saved earlier:

```yaml
        - run: |
            if [ -f /var/c3x-baseline/$BASE_REPO_NAME.json ]; then
              c3x diff \
                --baseline /var/c3x-baseline/$BASE_REPO_NAME.json \
                --path $PLANFILE.json \
                --budget-delta 50    # fail when PR adds >$50/mo
            fi
```

## Self-hosted pricing API

If you point c3x at your own `c3x-pricing-api` instead of the public
endpoint, set the endpoint (and, when the API has `API_KEY` enabled,
the matching token) in the Atlantis runner environment:

```yaml
    environment:
      C3X_PRICING_ENDPOINT: https://pricing.internal/graphql
      C3X_PRICING_TOKEN: ${C3X_PRICING_TOKEN}   # sent as Authorization: Bearer
```

c3x sends the token as `Authorization: Bearer <token>` (the pricing
API also accepts `X-Api-Key`) on every pricing request, including
`c3x pricing sync`. You can also pass it per-invocation with
`--pricing-token` instead of the env var. Leave both unset for an API
running without `API_KEY`. Verify connectivity and auth with
`c3x doctor`.

## Atlantis image with c3x

`examples/atlantis/Dockerfile` builds `c3x` from source and layers it
onto the official Atlantis image, so `c3x` + `terraform` + the standard
Atlantis shell tools are all on the path. The build context is the repo
root (the Dockerfile compiles `./cmd/c3x`), so build from a c3x checkout
and push to your own registry:

```bash
# from the root of a c3x checkout (check out the tag you want to ship)
docker build -f examples/atlantis/Dockerfile -t your-registry/c3x-atlantis:latest .
docker push your-registry/c3x-atlantis:latest
```

Reference it from your Atlantis deployment:

```yaml
# docker-compose.yml
services:
  atlantis:
    image: your-registry/c3x-atlantis:latest
    environment:
      ATLANTIS_GH_USER: ${ATLANTIS_GH_USER}
      ATLANTIS_GH_TOKEN: ${ATLANTIS_GH_TOKEN}
      # For a self-hosted pricing API with API_KEY set:
      # C3X_PRICING_ENDPOINT: https://pricing.internal/graphql
      # C3X_PRICING_TOKEN: ${C3X_PRICING_TOKEN}
```

There is no official `c3x-atlantis` image published yet; build your own
from the Dockerfile above. It compiles c3x from the checkout you build
from, so check out the c3x tag you want to ship before building, and
pin the Atlantis base tag (not `:latest`) in production.

## Troubleshooting

- **c3x comment fails with "PR number is required"** — Atlantis's
  custom-step env passes `PULL_NUM`. Make sure your shell command
  references it (`--pr "$PULL_NUM"`).
- **No comment appears** — c3x silently no-ops if the token has no
  write scope. Atlantis tokens typically need `repo` (GitHub) or
  `api` (GitLab) scope to post comments.
- **Estimate shows $0 for everything** — the plan JSON may have
  empty `after` blocks for unsupported actions. Pass `--show-skipped`
  to surface the affected resources.
