<!--
SPDX-FileCopyrightText: The OpenArtifact Authors

SPDX-License-Identifier: AGPL-3.0-or-later
-->

# provider-openartifact

A [Crossplane](https://crossplane.io) provider that manages an
[OpenArtifact](https://github.com/openartifact/openartifact) server declaratively:
projects, repositories, permission targets, service accounts, groups, webhooks, OIDC trust
policies and SSO providers.

The provider reconciles through `pkg/declarative`, the same engine as
`oa apply`. It validates, compares and writes objects exactly as the CLI does, and the
`forProvider` fields keep the names of the `openartifact.io/v1` manifests
(`repo_type`, `upstream_url`, `member_repos`, ...), so a manifest moves over with almost
no changes.

## Install

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-openartifact
spec:
  package: ghcr.io/openartifact/provider-openartifact:v0.1.0
```

It needs Crossplane v2 (managed resources are namespaced). Packages are built for
`linux/amd64` and `linux/arm64`, signed with cosign (keyless) and carry a build provenance
attestation. To verify one before installing it:

```sh
cosign verify ghcr.io/openartifact/provider-openartifact:v0.1.0 \
  --certificate-identity-regexp '^https://github.com/openartifact/provider-openartifact/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
gh attestation verify oci://ghcr.io/openartifact/provider-openartifact:v0.1.0 \
  --owner openartifact
```

## Connect to a server

Both modes are configured with a `ClusterProviderConfig` or a namespaced `ProviderConfig`;
managed resources select one with `spec.providerConfigRef` (`kind` and `name`).

| Mode | Use | Example |
| --- | --- | --- |
| `Secret` | An API token read from a Secret. The token needs the permission to manage repositories and access. | [`providerconfig-secret.yaml`](examples/providerconfig-secret.yaml) |
| `OIDC` | The provider pod's projected Kubernetes service-account token is exchanged for an OpenArtifact token and renewed before it expires. | [`providerconfig-oidc.yaml`](examples/providerconfig-oidc.yaml), [`deploymentruntimeconfig-oidc.yaml`](examples/deploymentruntimeconfig-oidc.yaml) |

> **OIDC mode needs OpenArtifact 0.29.0 or later and a trust policy with `token_kind: access`.**
> By default `POST /api/v1/auth/oidc/exchange` issues deploy tokens, and deploy tokens
> cannot call the management API (`403`). Against an older server, use `Secret`.
> Create the trust policy with `token_kind: access` for a dedicated service account that holds a `manage` permission target
> (see [CI trust policies](https://github.com/openartifact/openartifact/blob/main/docs/integrations/ci.md#tokens-that-can-manage));
> a policy without it keeps issuing deploy tokens and every call fails with `403`.

## Resources

| Kind | Group | Server object |
| --- | --- | --- |
| `Project` | `registry.openartifact.crossplane.io` | `Project` |
| `Repository` | `registry.openartifact.crossplane.io` | `Repository` |
| `Webhook` | `registry.openartifact.crossplane.io` | `Webhook` |
| `PermissionTarget` | `access.openartifact.crossplane.io` | `PermissionTarget` |
| `ServiceAccount` | `access.openartifact.crossplane.io` | `ServiceAccount` |
| `Group` | `access.openartifact.crossplane.io` | `Group` |
| `OIDCTrustPolicy` | `access.openartifact.crossplane.io` | `OIDCTrustPolicy` |
| `SSOProvider` | `access.openartifact.crossplane.io` | `SSOProvider` |

All are `v1alpha1`. Examples for each are in [`examples/`](examples/).

- **Name.** The object's name on the server is the `crossplane.io/external-name` annotation,
  which defaults to `metadata.name`. Set the annotation to manage a name that Kubernetes does
  not allow, or to import an existing object (with the `Observe` management policy first).
- **Project.** `Repository` takes its project from `forProvider.project`.
- **Repository of a webhook.** `Webhook` takes it from `forProvider.repository`; without it the
  webhook is global. The server keys repository webhooks by `<repository>/<name>`.
- **Status.** `status.atProvider.id` is the server's id of the object.

### Creating projects with a service account

The owner of a project must be a human user. Without `forProvider.members` the server takes the
user of the provider's token, so creating a `Project` with a service account's token fails with
`404 owner user not found`. Name an existing user as the first owner instead:

```yaml
forProvider:
  display_name: Platform
  members:
    - username: alice # a human user that exists on the server
      role: owner
```

- The service account needs global administrator rights: a permission target with the `manage`
  action, `repository_filter: .*` and `path_pattern: .*`. With a narrower one the server refuses to
  create projects (`403`).
- The first entry with `role: owner` must be the human user. Service accounts can follow it.
- `members` is authoritative: members that are not in the list are removed from the project.

### Immutable fields

`format` and `repo_type` of a `Repository` and `kind` of an `SSOProvider` cannot change on the
server. The CRD enforces it with `x-kubernetes-validations` (`self == oldSelf`), so the API server
rejects an edit before the provider sees it. Delete and recreate the object to change them.
`repository` of a `Webhook` is part of the webhook's identity on the server (moving it would
create a second webhook and leave the first behind), so it is immutable the same way.

### References and selectors

Instead of listing names, resources can point at other managed resources. The reference is
resolved to the target's external name and filled into the plain field.

| Field | Refs (`*_refs`) and selector | Target |
| --- | --- | --- |
| `Repository.project` | `project_ref`, `project_selector` | `Project` |
| `Repository.member_repos` | `member_repos_refs`, `member_repos_selector` | `Repository` |
| `Project.members[].username` | `service_account_ref`, `service_account_selector` (per entry) | `ServiceAccount` |
| `Project.groups[].group` | `group_ref`, `group_selector` (per entry) | `Group` |
| `Webhook.repository` | `repository_ref`, `repository_selector` | `Repository` |
| `OIDCTrustPolicy.service_account` | `service_account_ref`, `service_account_selector` | `ServiceAccount` |
| `Group.members` | `service_account_refs`, `service_account_selector` | `ServiceAccount` |
| `PermissionTarget.assignments.users` | `service_account_refs`, `service_account_selector` | `ServiceAccount` |
| `PermissionTarget.assignments.groups` | `group_refs`, `group_selector` | `Group` |

### Secrets

These fields name a key of a Secret in the resource's namespace:

| Field | Manifest field |
| --- | --- |
| `Repository.upstream_password_secret_ref` | `upstream_password` |
| `Webhook.secret_secret_ref` | `secret` |
| `SSOProvider.oidc_config.client_secret_secret_ref` | `oidc_config.client_secret` |

The value is read when the provider talks to the server and is never written to the resource,
its status or events.

**Rotation is detected as drift.** The server never returns a secret, so the provider keeps, in
`status.atProvider.secretDigests`, a keyed digest (HMAC-SHA256 keyed by the resource UID and
the field) of the value it last applied, and compares it with the digest of the Secret's current
value on every reconcile. A changed Secret makes the resource out of date (the `Diff` in the
logs says `secret changed: <field>`) and the next update sends the new value. This works for
any of the Secrets above, not only after another change.

- An update always sends the current value of every referenced Secret, along with whatever else
  changed. A proxy repository that moves to another origin therefore keeps its upstream password.
- A resource that has no digest yet (created before digests were kept, or imported with the
  `Observe` management policy) adopts the current Secret value: the provider assumes the server
  already holds it and records its digest without writing. A rotation made between the upgrade and
  the first reconcile is therefore not seen; touch the Secret again, or edit the resource, to
  apply it.
- If the server reports that no secret is set, the resource is out of date regardless and the
  update sets it.
- Changing which Secret or key is referenced is detected the same way as a rotation, because the
  digest is of the value.
- The Secret itself is not watched: a rotation is noticed at the next poll
  (`--poll`, one minute by default), not instantly.

### Deleting repositories and the server's trash

Deleting a `Repository` resource does not destroy the repository: the server moves it to its
trash (unless its `trash_retention_days` is `0`) and keeps it until the retention runs out. A
trashed repository still counts as owned by its project, so a `Project` that has one cannot be
deleted, and its delete is retried until the trash is emptied.

- **`forProvider.purge_on_delete`** (default `false`) makes the provider destroy the repository
  for good after the server has trashed it (`DELETE /api/v1/trash/repository/<id>`), so the
  `Project` can be deleted once its repositories are. The option is a setting of the provider and
  is not sent to the server. It needs an administrator token: the server's trash API is admin
  only, and a token without that right makes the delete fail with an error that says so. A purge
  that failed is retried on the next reconcile, and a repository that is no longer in the trash is
  treated as purged. It cannot be undone, unlike a trashed repository, which an administrator can
  restore until its retention runs out. A resource with `deletionPolicy: Orphan` (or a management
  policy without `Delete`) is neither deleted nor purged.
- **A `Project` that cannot be deleted explains why.** When the server refuses with `409`, the
  condition and events of the `Project` say what it still owns: the live repositories (delete
  their `Repository` resources first), or else the repositories in the trash. The server does not
  report which project a trashed repository belonged to, so the message lists the repositories in
  the server's trash (all projects, up to ten names) and how to get rid of them: set
  `purge_on_delete` on the `Repository` resources before deleting them, purge them with
  `DELETE /api/v1/trash/repository/<id>`, or restore them. Listing the trash needs an
  administrator token too; without one the message is the server's own.

### Management policies

All resources support Crossplane management policies and `deletionPolicy`. `Observe` only
reads the object; `LateInitialize` is a no-op because the provider never fills in `forProvider`.

## Behaviour and limits

- The provider writes no ownership markers and never prunes: it only touches objects that have a
  managed resource. This differs from `oa apply --prune`, which keeps its own bookkeeping.
- `group_mapping` and `permission_mapping` of an `SSOProvider` keep plain names: their keys are
  identity provider groups and their values are matched by name, so there is nothing to reference.

## Development

```sh
make generate   # deepcopy, managed-resource methodsets and CRDs (go tool controller-gen, angryjet)
make test
make lint       # golangci-lint
make xpkg       # runtime image (podman or docker) embedded into a Crossplane package
make reviewable # generate + lint + test
make e2e        # end-to-end test on a kind cluster, see below
```

`make e2e` (`hack/e2e.sh`) builds the package, creates a kind cluster, installs Crossplane v2
with helm and the package from a registry in the cluster, runs an OpenArtifact server with
Postgres (`OPENARTIFACT_IMAGE`, default the latest tested release), applies every file in
`examples/`, and checks that the objects are on the server, that a field changed in
Kubernetes and a change made on the server are corrected, that a rotated Secret is applied,
and that deleting the resources deletes the objects. It needs kind, kubectl, helm, the
Crossplane CLI, curl, openssl and podman or docker; `KEEP=1` leaves the cluster running and
`make e2e-clean` removes it. With rootless podman, run it under
`systemd-run --user --scope -p Delegate=yes`, which kind requires. In CI the `e2e` workflow runs
it nightly and on demand, not on pull requests.

To release, push a `vMAJOR.MINOR.PATCH` tag (`-rc.1` style suffixes become pre-releases) on
`main`. The `Release` workflow pushes the signed multi-arch package to
`ghcr.io/openartifact/provider-openartifact:<tag>` and creates the GitHub release with the
per-architecture `.xpkg` files.

## License

AGPL-3.0-or-later. See [LICENSE](LICENSE).
