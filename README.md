# smart-exporter

Prometheus exporter for S.M.A.R.T. values of all local disks (ATA/SATA, SAS, NVMe).
Runs `smartctl --json` (smartmontools ≥ 7) on every scrape; disks are discovered with `smartctl --scan-open`.

## Metrics

| Metric | Labels |
|---|---|
| `smart_device_up` | device |
| `smart_device_standby` (1 = disk asleep, skipped so it isn't spun up; its other metrics are absent for that scrape) | device |
| `smart_device_info` | device, model, serial, firmware |
| `smart_device_smart_passed`, `smart_device_temperature_celsius`, `smart_device_power_on_hours`, `smart_device_power_cycles`, `smart_device_capacity_bytes`, `smart_device_smartctl_exit_status` | device |
| `smart_ata_attribute_{value,worst,threshold,raw_value}` | device, id, name |
| `smart_nvme_<field>` (every numeric NVMe health log field, e.g. `smart_nvme_percentage_used`, `smart_nvme_media_errors`) | device |

## Run

```sh
docker run --rm --privileged -v /dev:/dev:ro -p 9633:9633 ghcr.io/franznemeth/smart-exporter:latest
curl localhost:9633/metrics
```

Flags: `--listen` (default `:9633`), `--smartctl` (default `smartctl`).

## Kubernetes

```sh
helm install smart-exporter oci://ghcr.io/franznemeth/charts/smart-exporter
```

Deploys a privileged DaemonSet with host `/dev` mounted. Pods carry `prometheus.io/scrape` annotations;
set `podMonitor.enabled=true` for prometheus-operator.

**Dynatrace:** `--set dynatrace.scrape=true` adds `metrics.dynatrace.com/scrape|port|path` pod annotations.
Requires an in-cluster ActiveGate with "Monitor annotated Prometheus exporters" enabled in the Kubernetes settings.
Pods are scraped directly, so no Service is needed. With the newer Dynatrace Operator OTel-based
Prometheus monitoring (experimental), use `podMonitor.enabled=true` and add the label `prometheus.dynatrace.com: "true"` under `podMonitor.labels` instead.

## Release

Push a tag `vX.Y.Z`. CI tests, then builds and pushes the multi-arch (amd64, arm64, arm/v7) image `ghcr.io/franznemeth/smart-exporter:X.Y.Z`,
pushes the Helm chart to `oci://ghcr.io/franznemeth/charts/smart-exporter` as version `X.Y.Z`, and creates a GitHub release.
