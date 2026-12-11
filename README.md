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

> **OIDC mode needs a server that can issue access tokens from a trust policy.**
> By default `POST /api/v1/auth/oidc/exchange` issues deploy tokens, and deploy tokens
> cannot call the management API (`403`). The server change that adds `token_kind: access`
> to trust policies is [openartifact/openartifact#583](https://github.com/openartifact/openartifact/pull/583).
> Until it is released, use `Secret`. Once it is, create the trust policy with
> `token_kind: access` for a dedicated service account that holds a `manage` permission target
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
its status or events. The provider does not read a secret back from the server, so
**changing the value in the Secret is not detected as drift**: it is applied the next time
something else about the object changes.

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
```

To release, push a `vMAJOR.MINOR.PATCH` tag (`-rc.1` style suffixes become pre-releases) on
`main`. The `Release` workflow pushes the signed multi-arch package to
`ghcr.io/openartifact/provider-openartifact:<tag>` and creates the GitHub release with the
per-architecture `.xpkg` files.

## License

AGPL-3.0-or-later. See [LICENSE](LICENSE).
