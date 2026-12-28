#!/usr/bin/env bash
# SPDX-FileCopyrightText: The OpenArtifact Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# End-to-end test of the provider against a real OpenArtifact server.
#
# It creates a kind cluster, installs Crossplane v2 with helm, pushes the locally
# built package to a registry inside the cluster, installs it, runs an OpenArtifact
# server (with Postgres) in the cluster, applies every example, and checks that the
# objects reach the server, that drift and a rotated Secret are corrected, and that
# deleting the resources deletes the objects.
#
#   hack/e2e.sh [run|up|down]
#
# run (default) does everything and removes the cluster at the end (E2E_KEEP=1 keeps
# it); up stops after the provider is installed and the server is running; down
# removes the cluster. Needs kind, kubectl, helm, curl, openssl and podman or docker.
# The package and runtime image come from `make xpkg` (see `make e2e`).
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

CLUSTER=${E2E_CLUSTER:-oa-e2e}
WORK=${E2E_DIR:-$ROOT/_output/e2e}
CROSSPLANE_CHART_VERSION=${CROSSPLANE_CHART_VERSION:-2.5.0}
OPENARTIFACT_IMAGE=${OPENARTIFACT_IMAGE:-ghcr.io/openartifact/openartifact:0.33.0}
POSTGRES_IMAGE=${POSTGRES_IMAGE:-docker.io/library/postgres:17-alpine}
REGISTRY_IMAGE=${REGISTRY_IMAGE:-docker.io/library/registry:2}
POLL=${E2E_POLL:-10s}
TIMEOUT=${E2E_TIMEOUT:-300s}
NS=oa-e2e

CONTAINER_TOOL=${CONTAINER_TOOL:-$(command -v podman || command -v docker || true)}
XPKG=${XPKG:-}
RUNTIME_IMAGE=${RUNTIME_IMAGE:-}

# Names of the resources the examples create, in the order they are checked.
RESOURCES=(
	serviceaccounts.access.openartifact.crossplane.io
	groups.access.openartifact.crossplane.io
	projects.registry.openartifact.crossplane.io
	repositories.registry.openartifact.crossplane.io
	permissiontargets.access.openartifact.crossplane.io
	oidctrustpolicies.access.openartifact.crossplane.io
	webhooks.registry.openartifact.crossplane.io
	ssoproviders.access.openartifact.crossplane.io
)
EXAMPLES=(serviceaccount group project repository permissiontarget oidctrustpolicy webhook ssoprovider)

log() { printf '\n==> %s\n' "$*" >&2; }
fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

case "$(basename "${CONTAINER_TOOL:-}")" in
podman) export KIND_EXPERIMENTAL_PROVIDER=podman ;;
docker) ;;
*) fail "podman or docker is required (set CONTAINER_TOOL)" ;;
esac

export KUBECONFIG="$WORK/kubeconfig"
# Keep helm away from the repositories configured for the user.
export HELM_CONFIG_HOME="$WORK/helm/config" HELM_CACHE_HOME="$WORK/helm/cache" HELM_DATA_HOME="$WORK/helm/data"
export HELM_REPOSITORY_CONFIG="$WORK/helm/repositories.yaml" HELM_REPOSITORY_CACHE="$WORK/helm/repository"
PIDS=()

cleanup_pids() {
	local pid
	for pid in "${PIDS[@]:-}"; do
		[[ -n $pid ]] && kill "$pid" 2>/dev/null || true
	done
	PIDS=()
}

down() {
	cleanup_pids
	kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
	rm -rf "$WORK"
}

diagnostics() {
	set +e
	log "diagnostics"
	kubectl get pods -A 2>&1 | tail -n 40
	kubectl get providers,providerrevisions 2>&1 | tail -n 10
	kubectl -n default get managed 2>&1 | tail -n 40
	kubectl -n default describe repositories,webhooks,ssoproviders,projects 2>&1 | grep -E 'Message|Name:|Reason' | head -n 40
	kubectl -n crossplane-system logs -l pkg.crossplane.io/provider=provider-openartifact --tail=60 2>&1
	kubectl -n "$NS" logs deploy/openartifact --tail=30 2>&1
}

on_exit() {
	local rc=$?
	trap - EXIT
	if [[ $rc -ne 0 && -f $KUBECONFIG ]]; then
		diagnostics
	fi
	if [[ ${E2E_KEEP:-} == 1 && $MODE != down ]]; then
		log "keeping cluster $CLUSTER (KUBECONFIG=$KUBECONFIG); remove it with: hack/e2e.sh down"
		cleanup_pids
	else
		down
	fi
	exit $rc
}

# retry SECONDS COMMAND...: run the command until it succeeds or the time is up.
retry() {
	local deadline=$((SECONDS + $1))
	shift
	until "$@"; do
		((SECONDS < deadline)) || return 1
		sleep 2
	done
}

# oa_export KIND: the manifests of the server's objects of a kind, through the oa
# binary of the server image.
oa_export() {
	kubectl -n "$NS" exec deploy/openartifact -- oa --server http://localhost:8080 --token "$TOKEN" \
		export --kind "$1" 2>/dev/null
}

# on_server KIND NAME: whether the server has an object of KIND called NAME.
on_server() {
	oa_export "$1" | grep -E "^  name: ['\"]?$2['\"]?\$" >/dev/null
}

# on_server_field KIND NAME KEY VALUE: whether KEY of the object has VALUE.
on_server_field() {
	oa_export "$1" | awk -v name="$2" -v key="$3" -v want="$4" '
		/^---/ { inobj = 0 }
		$0 ~ "^  name: [\"\x27]?" name "[\"\x27]?$" { inobj = 1 }
		inobj && $1 == key ":" { sub(/^[^:]*: */, ""); gsub(/^["\x27]|["\x27]$/, ""); if ($0 == want) found = 1 }
		END { exit !found }'
}

# on_server_item KIND NAME VALUE: whether a list of the object holds VALUE.
on_server_item() {
	oa_export "$1" | awk -v name="$2" -v want="$3" '
		/^---/ { inobj = 0 }
		$0 ~ "^  name: [\"\x27]?" name "[\"\x27]?$" { inobj = 1 }
		inobj && $1 == "-" { sub(/^ *- */, ""); gsub(/^["\x27]|["\x27]$/, ""); if ($0 == want) found = 1 }
		END { exit !found }'
}

need() {
	local t
	for t in "$@"; do
		command -v "$t" >/dev/null || fail "$t is required"
	done
}

up() {
	need kind kubectl helm curl openssl
	[[ -f $XPKG ]] || fail "XPKG must point at the built package (run make e2e)"
	[[ -n $RUNTIME_IMAGE ]] || fail "RUNTIME_IMAGE must name the runtime image built with the package"
	need crossplane

	down
	mkdir -p "$WORK"

	log "creating kind cluster $CLUSTER"
	kind create cluster --name "$CLUSTER" --kubeconfig "$KUBECONFIG" --wait 120s

	log "installing Crossplane $CROSSPLANE_CHART_VERSION"
	helm install crossplane crossplane --repo https://charts.crossplane.io/stable \
		--version "$CROSSPLANE_CHART_VERSION" --namespace crossplane-system --create-namespace --wait --timeout 5m

	install_provider
	install_server
	[[ $MODE == up ]] && return 0

	configure_provider
	run_tests
}

# install_provider pushes the package to a registry in the cluster and installs it.
# The registry is reached by its cluster IP, which Crossplane (go-containerregistry)
# talks to over plain http because it is a private address; the node is given the
# runtime image directly, so it never has to pull from the registry.
install_provider() {
	log "starting the package registry"
	kubectl create namespace registry
	kubectl -n registry apply -f - <<EOF
apiVersion: apps/v1
kind: Deployment
metadata: {name: registry}
spec:
  selector: {matchLabels: {app: registry}}
  template:
    metadata: {labels: {app: registry}}
    spec:
      containers:
        - name: registry
          image: $REGISTRY_IMAGE
          ports: [{containerPort: 5000}]
---
apiVersion: v1
kind: Service
metadata: {name: registry}
spec:
  selector: {app: registry}
  ports: [{port: 5000}]
EOF
	kubectl -n registry rollout status deploy/registry --timeout="$TIMEOUT"
	REGISTRY_IP=$(kubectl -n registry get svc registry -o jsonpath='{.spec.clusterIP}')

	local port=15000
	kubectl -n registry port-forward svc/registry "$port:5000" >"$WORK/registry-forward.log" 2>&1 &
	PIDS+=($!)
	retry 30 curl -fsS "http://localhost:$port/v2/" >/dev/null || fail "registry is not reachable"

	log "pushing the package"
	crossplane xpkg push "localhost:$port/provider-openartifact:e2e" -f "$XPKG"

	log "loading the runtime image into the node"
	local ref="$REGISTRY_IP:5000/provider-openartifact:e2e"
	"$CONTAINER_TOOL" tag "$RUNTIME_IMAGE" "$ref"
	"$CONTAINER_TOOL" save "$ref" -o "$WORK/runtime.tar"
	kind load image-archive "$WORK/runtime.tar" --name "$CLUSTER"
	rm -f "$WORK/runtime.tar"

	log "installing the provider"
	kubectl apply -f - <<EOF
apiVersion: pkg.crossplane.io/v1beta1
kind: DeploymentRuntimeConfig
metadata: {name: e2e}
spec:
  deploymentTemplate:
    spec:
      selector: {}
      template:
        spec:
          containers:
            - name: package-runtime
              args: ["--debug", "--poll=$POLL"]
---
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata: {name: provider-openartifact}
spec:
  package: $ref
  packagePullPolicy: IfNotPresent
  runtimeConfigRef: {name: e2e}
EOF
	retry 300 kubectl wait provider.pkg.crossplane.io/provider-openartifact --for=condition=Healthy --timeout=10s ||
		fail "the provider did not become healthy"
	retry 120 kubectl get crd repositories.registry.openartifact.crossplane.io >/dev/null || fail "the CRDs were not installed"
}

# install_server runs OpenArtifact with Postgres. The administrator token is created
# by the server at its first start (bootstrap.adminTokenFile) and is the token the
# provider uses.
install_server() {
	log "starting the OpenArtifact server ($OPENARTIFACT_IMAGE)"
	TOKEN="oa_pat_$(openssl rand -hex 24)"
	kubectl create namespace "$NS"
	kubectl -n "$NS" create secret generic openartifact \
		--from-literal=admin-token="$TOKEN" \
		--from-literal=hmac-key="$(openssl rand -hex 32)" \
		--from-literal=secret-key="$(openssl rand -hex 32)" \
		--from-literal=db-password="$(openssl rand -hex 16)"
	kubectl -n "$NS" apply -f - <<EOF
apiVersion: apps/v1
kind: Deployment
metadata: {name: postgres}
spec:
  selector: {matchLabels: {app: postgres}}
  template:
    metadata: {labels: {app: postgres}}
    spec:
      containers:
        - name: postgres
          image: $POSTGRES_IMAGE
          env:
            - {name: POSTGRES_USER, value: openartifact}
            - {name: POSTGRES_DB, value: openartifact}
            - name: POSTGRES_PASSWORD
              valueFrom: {secretKeyRef: {name: openartifact, key: db-password}}
          readinessProbe:
            exec: {command: [pg_isready, -U, openartifact]}
            periodSeconds: 3
---
apiVersion: v1
kind: Service
metadata: {name: postgres}
spec:
  selector: {app: postgres}
  ports: [{port: 5432}]
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: openartifact}
spec:
  selector: {matchLabels: {app: openartifact}}
  template:
    metadata: {labels: {app: openartifact}}
    spec:
      securityContext: {runAsUser: 10001, runAsGroup: 10001, fsGroup: 10001}
      containers:
        - name: openartifact
          image: $OPENARTIFACT_IMAGE
          env:
            - {name: SERVER_HOST, value: 0.0.0.0}
            - {name: SERVER_PORT, value: "8080"}
            - {name: DB_DRIVER, value: postgres}
            - {name: DB_HOST, value: postgres}
            - {name: DB_PORT, value: "5432"}
            - {name: DB_USER, value: openartifact}
            - {name: DB_NAME, value: openartifact}
            - {name: DB_SSLMODE, value: disable}
            - name: DB_PASSWORD
              valueFrom: {secretKeyRef: {name: openartifact, key: db-password}}
            - {name: STORAGE_BACKEND, value: filesystem}
            - {name: STORAGE_PATH, value: /var/lib/artifacts}
            - name: AUTH_HMAC_KEY
              valueFrom: {secretKeyRef: {name: openartifact, key: hmac-key}}
            - name: OPENARTIFACT_SECRET_KEY
              valueFrom: {secretKeyRef: {name: openartifact, key: secret-key}}
            - {name: OPENARTIFACT_BOOTSTRAP_ADMIN_TOKEN_FILE, value: /run/secrets/openartifact/admin-token}
          ports: [{containerPort: 8080}]
          readinessProbe:
            httpGet: {path: /ready, port: 8080}
            periodSeconds: 3
          volumeMounts:
            - {name: artifacts, mountPath: /var/lib/artifacts}
            - {name: secrets, mountPath: /run/secrets/openartifact, readOnly: true}
      volumes:
        - {name: artifacts, emptyDir: {}}
        - name: secrets
          secret: {secretName: openartifact}
---
apiVersion: v1
kind: Service
metadata: {name: openartifact}
spec:
  selector: {app: openartifact}
  ports: [{port: 8080}]
EOF
	kubectl -n "$NS" rollout status deploy/postgres --timeout="$TIMEOUT"
	kubectl -n "$NS" rollout status deploy/openartifact --timeout="$TIMEOUT"
}

configure_provider() {
	log "creating the ProviderConfig"
	kubectl -n crossplane-system create secret generic openartifact-token --from-literal=token="$TOKEN"
	kubectl apply -f - <<EOF
apiVersion: openartifact.crossplane.io/v1alpha1
kind: ClusterProviderConfig
metadata: {name: default}
spec:
  endpoint: http://openartifact.$NS.svc:8080
  credentials:
    source: Secret
    secretRef:
      namespace: crossplane-system
      name: openartifact-token
      key: token
EOF
}

apply_examples() {
	local e
	for e in "${EXAMPLES[@]}"; do
		kubectl apply -f "$ROOT/examples/$e.yaml"
	done
}

wait_all() {
	local r
	for r in "${RESOURCES[@]}"; do
		kubectl -n default wait "$r" --all --for=condition=Synced --timeout="$TIMEOUT"
		kubectl -n default wait "$r" --all --for=condition=Ready --timeout="$TIMEOUT"
	done
}

run_tests() {
	log "creating the Secrets the examples refer to"
	kubectl -n default create secret generic maven-central-credentials --from-literal=password=first-password
	kubectl -n default create secret generic notify-ci-webhook --from-literal=secret=first-webhook-secret
	kubectl -n default create secret generic okta-credentials --from-literal=client-secret=first-client-secret

	log "applying the examples"
	apply_examples
	wait_all

	log "checking the objects on the server"
	on_server ServiceAccount ci-bot || fail "service account ci-bot is not on the server"
	on_server Group release-engineers || fail "group release-engineers is not on the server"
	on_server Project platform || fail "project platform is not on the server"
	on_server Repository maven-releases || fail "repository maven-releases is not on the server"
	on_server Repository maven-central || fail "repository maven-central is not on the server"
	on_server Repository maven-all || fail "repository maven-all is not on the server"
	on_server PermissionTarget maven-publish || fail "permission target maven-publish is not on the server"
	on_server OIDCTrustPolicy github-actions || fail "OIDC trust policy github-actions is not on the server"
	on_server Webhook notify-ci || fail "webhook notify-ci is not on the server"
	on_server SSOProvider okta || fail "SSO provider okta is not on the server"
	on_server_field Repository maven-releases description "Release artifacts" || fail "repository description differs"
	on_server_field Repository maven-all login_challenge true || fail "login_challenge is not set on maven-all"
	on_server_field Repository npm-dev allow_full_unpublish true || fail "allow_full_unpublish is not set on npm-dev"
	on_server_item Repository sources https://nginx.org || fail "sources lacks the upstream https://nginx.org"
	on_server_item Repository sources https://github.com || fail "sources lacks the upstream https://github.com"

	log "changing a field of the managed resource"
	kubectl -n default patch repository.registry.openartifact.crossplane.io maven-releases --type merge \
		-p '{"spec":{"forProvider":{"description":"Changed in Kubernetes"}}}'
	retry 120 on_server_field Repository maven-releases description "Changed in Kubernetes" ||
		fail "the new description did not reach the server"

	log "correcting drift made on the server"
	local forward_port=18080
	kubectl -n "$NS" port-forward svc/openartifact "$forward_port:8080" >"$WORK/server-forward.log" 2>&1 &
	PIDS+=($!)
	retry 30 curl -fsS "http://localhost:$forward_port/health" >/dev/null || fail "the server is not reachable"
	curl -fsS -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
		-d '{"description":"Tampered with"}' "http://localhost:$forward_port/api/v1/repository/maven-releases" >/dev/null
	on_server_field Repository maven-releases description "Tampered with" || fail "the server did not take the out-of-band change"
	retry 120 on_server_field Repository maven-releases description "Changed in Kubernetes" ||
		fail "the provider did not correct the drift"

	log "detecting a rotated Secret"
	local before after
	before=$(kubectl -n default get repository.registry.openartifact.crossplane.io maven-central \
		-o jsonpath='{.status.atProvider.secretDigests.upstream_password}')
	[[ -n $before ]] || fail "no secret digest is recorded for maven-central"
	kubectl -n default patch secret maven-central-credentials --type merge -p '{"stringData":{"password":"rotated-password"}}'
	rotated() {
		after=$(kubectl -n default get repository.registry.openartifact.crossplane.io maven-central \
			-o jsonpath='{.status.atProvider.secretDigests.upstream_password}')
		[[ -n $after && $after != "$before" ]]
	}
	retry 120 rotated || fail "the rotated Secret was not applied (digest unchanged)"
	wait_all

	log "deleting the resources"
	local e
	for e in "${EXAMPLES[@]}"; do
		kubectl delete -f "$ROOT/examples/$e.yaml" --wait=false --ignore-not-found
	done
	for r in "${RESOURCES[@]}"; do
		kubectl -n default wait "$r" --all --for=delete --timeout="$TIMEOUT"
	done

	# The examples set purge_on_delete, so no repository is left in the server's
	# trash, where it would keep the project from being deleted.
	log "checking the repositories were purged, not left in the trash"
	local trashed
	trashed=$(curl -fsS -H "Authorization: Bearer $TOKEN" \
		"http://localhost:$forward_port/api/v1/trash?kind=repository&limit=1" | grep -o '"total":[0-9]*')
	[[ $trashed == '"total":0' ]] || fail "repositories are left in the server's trash ($trashed)"

	log "checking the objects are gone from the server"
	! on_server Repository maven-releases || fail "repository maven-releases is still on the server"
	! on_server Project platform || fail "project platform is still on the server"
	! on_server Webhook notify-ci || fail "webhook notify-ci is still on the server"
	! on_server SSOProvider okta || fail "SSO provider okta is still on the server"
	! on_server OIDCTrustPolicy github-actions || fail "OIDC trust policy github-actions is still on the server"
	! on_server ServiceAccount ci-bot || fail "service account ci-bot is still on the server"
	! on_server Group release-engineers || fail "group release-engineers is still on the server"
	! on_server PermissionTarget maven-publish || fail "permission target maven-publish is still on the server"

	log "end-to-end test passed"
}

MODE=${1:-run}
case "$MODE" in
run | up)
	trap on_exit EXIT
	up
	;;
down)
	down
	;;
*)
	fail "usage: hack/e2e.sh [run|up|down]"
	;;
esac
