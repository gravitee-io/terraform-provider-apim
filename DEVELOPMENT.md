# Local Development with Kind

This guide explains how to run a local Gravitee APIM environment for development and testing. `make start-cluster` creates a [Kind](https://kind.sigs.k8s.io/) cluster with [gck](https://github.com/gravitee-io-labs/gck): APIM, an AM that serves as the Dynamic Client Registration (DCR) provider of APIM, MongoDB, and the MCP server the catalog tests register. Nothing the tests call lives outside the cluster.

## Prerequisites

- [Docker](https://docs.docker.com/get-docker/)
- [kubectl](https://kubernetes.io/docs/tasks/tools/)
- [Node.js](https://nodejs.org/) (for the `npx zx` orchestration script)
- [Go](https://go.dev/doc/install) (to run gck, and to build and test the provider)
- [Terraform](https://developer.hashicorp.com/terraform/install) (to run acceptance and example tests)
- [OpenTofu](https://opentofu.org/docs/intro/install/) (alternative to Terraform, used by example tests)
- Access to the `graviteeio.azurecr.io` container registry (for pulling APIM and AM images)
- A Gravitee licence at `~/opt/gravitee/license.key`, or another path in `LICENSE_FILE`. Without it APIM refuses the DCR provider and the examples that create OAuth applications fail

gck embeds Kind and Helm: neither needs installing. `make start-cluster` runs it with `go run` at `GCK_VERSION` (Makefile), and reads its registry of APIM and AM definitions from the same module version.

## Quick Start

Start a local cluster running the default APIM and AM versions:

```bash
make start-cluster
```

This creates a Kind cluster named `gravitee`, preloads the images, deploys APIM and AM in the `gravitee` namespace, applies the default APIM settings, and makes AM the DCR provider of APIM. It fails when a `gravitee` cluster already exists.

Once the cluster is ready, the following endpoints are available:

| Service              | URL                               |
|----------------------|-----------------------------------|
| Management API       | http://localhost:30083/management |
| Automation API       | http://localhost:30083/automation |
| Gateway (HTTP)       | http://localhost:30082            |
| Gateway (HTTPS/mTLS) | https://localhost:30084           |
| AM Management API    | http://localhost:30093/management |
| AM Gateway           | http://localhost:30092            |

Default credentials: `admin` / `admin` for APIM, `admin` / `adminadmin` for AM.

To tear down the cluster:

```bash
make stop-cluster
```

## Consoles

The cluster runs without the APIM and AM consoles, as in CI. `APIM_UI=true` keeps them, at http://localhost:30080 (APIM) and http://localhost:30090 (AM):

```bash
APIM_UI=true make start-cluster
```

## Configuring the APIM and AM Versions

### Default Versions

The default APIM build is defined in `hack/apim.yaml`, the AM build in `hack/am.yaml`:

```yaml
apim:
  image:
    registry: graviteeio.azurecr.io
    version: master-latest
  chart:
    registry: oci://graviteeio.azurecr.io/helm/apim3
    version: 4.14.*
```

To change the default version for all local runs, edit these files directly.

### Overriding via Environment Variables

You can override the versions without modifying any files by setting environment variables:

| Variable              | Description                                  | Default                                      |
|-----------------------|----------------------------------------------|----------------------------------------------|
| `APIM_IMAGE_TAG`      | Docker image tag for APIM components         | `image.version` of `hack/apim.yaml`          |
| `APIM_IMAGE_REGISTRY` | Docker registry for APIM images              | `image.registry` of `hack/apim.yaml`         |
| `APIM_CHART_VERSION`  | Helm chart version of APIM                   | `chart.version` of `hack/apim.yaml`          |
| `APIM_CHART_REGISTRY` | Helm chart of APIM                           | `chart.registry` of `hack/apim.yaml`         |
| `AM_IMAGE_TAG`        | Docker image tag for AM components           | `image.version` of `hack/am.yaml`            |
| `AM_IMAGE_REGISTRY`   | Docker registry for AM images                | `image.registry` of `hack/am.yaml`           |
| `AM_CHART_VERSION`    | Helm chart version of AM                     | `chart.version` of `hack/am.yaml`            |
| `AM_CHART_REGISTRY`   | Helm chart of AM                             | `chart.registry` of `hack/am.yaml`           |
| `APIM_UI`             | Keep the APIM and AM consoles (`true`/`false`) | `false`                                    |
| `LICENSE_FILE`        | Gravitee licence file                        | `~/opt/gravitee/license.key`                 |
| `GCK_VERSION`         | gck module version, which also pins its registry | `GCK_VERSION` of the Makefile            |

gck pulls the APIM gateway and Management API images with a `-debian` suffix on the tag.

### Examples

Run a specific released APIM version:

```bash
APIM_IMAGE_REGISTRY=graviteeio APIM_IMAGE_TAG=4.10.5 APIM_CHART_REGISTRY="graviteeio/apim3" APIM_CHART_VERSION=4.10.5 make stop-cluster start-cluster
```

Run an older version (using the latest commit):

```bash
APIM_IMAGE_TAG=4.12.x-latest APIM_CHART_VERSION="4.12.*" make start-cluster
```

Run the latest development build:

```bash
APIM_IMAGE_TAG=master-latest APIM_CHART_VERSION="4.14.*" make start-cluster
```

## Running Tests

All test commands assume a running APIM instance (via Kind or otherwise) at `http://localhost:30083/automation`.

### Unit Tests (no APIM required)

```bash
make unit-tests
```

### Acceptance Tests

```bash
make acceptance-tests
```

To run a single test:

```bash
APIM_USERNAME=admin APIM_PASSWORD=admin APIM_SERVER_URL=http://localhost:30083/automation \
  TF_ACC=1 go test -count=1 -v -run TestAccApiv4Resource ./tests/acceptance
```

### Example Tests

These run actual Terraform configurations from the `examples/` directory. Requires a local provider build:

```bash
make examples-tests
```

### Testing Against a Custom APIM URL

If your APIM instance is not running on the default Kind ports, override the connection settings:

```bash
APIM_SERVER_URL=http://your-host:port/automation \
APIM_USERNAME=admin \
APIM_PASSWORD=admin \
  make acceptance-tests
```

## Port Mappings

The Kind cluster exposes the following NodePorts to the host:

| Port  | Service                                |
|-------|----------------------------------------|
| 30080 | APIM Console UI (`APIM_UI=true`)       |
| 30082 | APIM Gateway (HTTP)                    |
| 30083 | APIM Management API                    |
| 30084 | APIM Gateway (HTTPS/mTLS)              |
| 30090 | AM Console UI (`APIM_UI=true`)         |
| 30092 | AM Gateway                             |
| 30093 | AM Management API                      |

## Troubleshooting

### Check Pod Status

```bash
kubectl get pods -n gravitee
```

### View APIM Logs

```bash
kubectl logs -n gravitee -l app.kubernetes.io/name=apim3 --tail=100
```

### Cluster Won't Start

If the cluster fails to start, delete it and try again:

```bash
make stop-cluster
make start-cluster
```

### Images Fail to Pull

Ensure you are authenticated to the `graviteeio.azurecr.io` registry:

```bash
docker login graviteeio.azurecr.io
```

### Pods Stuck in Pending/CrashLoopBackOff

Check events and resource usage:

```bash
kubectl describe pod -n gravitee <pod-name>
docker stats --no-stream gravitee-control-plane
```

Kind clusters share resources with your Docker daemon. The cluster runs four JVMs (the APIM and AM Management APIs and gateways) next to MongoDB. Once started, it takes 3.3 to 3.5 GiB (`docker stats` in CI, APIM 4.10.x and master): give Docker at least 6 GB.
