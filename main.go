// smart-exporter exposes S.M.A.R.T. data of all local disks as Prometheus metrics.
// It shells out to smartctl (smartmontools >= 7.0, JSON output) on every scrape.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os/exec"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var smartctl = flag.String("smartctl", "smartctl", "path to smartctl binary")

// standbyExit is the exit status we ask smartctl for when a disk sleeps. The default (2) collides
// with "device open failed"; 255 can't occur otherwise (bit 0 = usage error always exits alone).
const standbyExit = 255

type device struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type smartData struct {
	Smartctl struct {
		ExitStatus int `json:"exit_status"`
	} `json:"smartctl"`
	ModelName       string `json:"model_name"`
	SerialNumber    string `json:"serial_number"`
	FirmwareVersion string `json:"firmware_version"`
	UserCapacity    struct {
		Bytes float64 `json:"bytes"`
	} `json:"user_capacity"`
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature *struct {
		Current float64 `json:"current"`
	} `json:"temperature"`
	PowerOnTime *struct {
		Hours float64 `json:"hours"`
	} `json:"power_on_time"`
	PowerCycleCount *float64 `json:"power_cycle_count"`
	ATA             struct {
		Table []struct {
			ID     int     `json:"id"`
			Name   string  `json:"name"`
			Value  float64 `json:"value"`
			Worst  float64 `json:"worst"`
			Thresh float64 `json:"thresh"`
			Raw    struct {
				Value float64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe map[string]any `json:"nvme_smart_health_information_log"`
}

func desc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("smart_"+name, help, append([]string{"device"}, labels...), nil)
}

var (
	upDesc       = desc("device_up", "1 if smartctl could read the device.")
	infoDesc     = desc("device_info", "Device identity.", "model", "serial", "firmware")
	capDesc      = desc("device_capacity_bytes", "Device capacity in bytes.")
	passedDesc   = desc("device_smart_passed", "1 if the overall SMART health self-assessment passed.")
	tempDesc     = desc("device_temperature_celsius", "Current device temperature.")
	pohDesc      = desc("device_power_on_hours", "Power-on hours.")
	pccDesc      = desc("device_power_cycles", "Power cycle count.")
	standbyDesc  = desc("device_standby", "1 if the disk was asleep and skipped to avoid spinning it up; other metrics are absent then.")
	exitDesc     = desc("device_smartctl_exit_status", "smartctl exit status bitmask (see man smartctl).")
	attrValDesc  = desc("ata_attribute_value", "ATA SMART attribute normalized value.", "id", "name")
	attrWrstDesc = desc("ata_attribute_worst", "ATA SMART attribute worst normalized value.", "id", "name")
	attrThrDesc  = desc("ata_attribute_threshold", "ATA SMART attribute threshold.", "id", "name")
	attrRawDesc  = desc("ata_attribute_raw_value", "ATA SMART attribute raw value.", "id", "name")
)

type collector struct{}

// Describe sends nothing: NVMe metric names are discovered at scrape time (unchecked collector).
func (collector) Describe(chan<- *prometheus.Desc) {}

func (collector) Collect(ch chan<- prometheus.Metric) {
	out, _ := exec.Command(*smartctl, "--json", "--scan-open").Output()
	var scan struct {
		Devices []device `json:"devices"`
	}
	if err := json.Unmarshal(out, &scan); err != nil {
		log.Printf("smartctl --scan-open: %v", err)
		return
	}
	for _, d := range scan.Devices {
		// smartctl exits non-zero for many non-fatal conditions, so judge by the JSON, not the exit code.
		// -n standby: don't spin up sleeping ATA/SCSI disks; exit with standbyExit instead (NVMe ignores -n).
		out, _ := exec.Command(*smartctl, "--json", "--xall", "-n", "standby,"+strconv.Itoa(standbyExit), "-d", d.Type, d.Name).Output()
		collectDevice(ch, d.Name, out)
	}
}

func gauge(ch chan<- prometheus.Metric, d *prometheus.Desc, v float64, labels ...string) {
	ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func collectDevice(ch chan<- prometheus.Metric, dev string, out []byte) {
	var s smartData
	err := json.Unmarshal(out, &s)
	standby := err == nil && s.Smartctl.ExitStatus == standbyExit
	gauge(ch, standbyDesc, b2f(standby), dev)
	if standby {
		gauge(ch, upDesc, 1, dev)
		return
	}
	// exit status bits 0/1: command line error or device open failed -> no usable data.
	ok := err == nil && s.Smartctl.ExitStatus&0b11 == 0
	gauge(ch, upDesc, b2f(ok), dev)
	if err == nil {
		gauge(ch, exitDesc, float64(s.Smartctl.ExitStatus), dev)
	}
	if !ok {
		log.Printf("%s: unreadable (err=%v exit=%d)", dev, err, s.Smartctl.ExitStatus)
		return
	}
	gauge(ch, infoDesc, 1, dev, s.ModelName, s.SerialNumber, s.FirmwareVersion)
	gauge(ch, capDesc, s.UserCapacity.Bytes, dev)
	if s.SmartStatus != nil {
		gauge(ch, passedDesc, b2f(s.SmartStatus.Passed), dev)
	}
	if s.Temperature != nil {
		gauge(ch, tempDesc, s.Temperature.Current, dev)
	}
	if s.PowerOnTime != nil {
		gauge(ch, pohDesc, s.PowerOnTime.Hours, dev)
	}
	if s.PowerCycleCount != nil {
		gauge(ch, pccDesc, *s.PowerCycleCount, dev)
	}
	for _, a := range s.ATA.Table {
		l := []string{dev, strconv.Itoa(a.ID), a.Name}
		gauge(ch, attrValDesc, a.Value, l...)
		gauge(ch, attrWrstDesc, a.Worst, l...)
		gauge(ch, attrThrDesc, a.Thresh, l...)
		gauge(ch, attrRawDesc, a.Raw.Value, l...)
	}
	for k, v := range s.NVMe {
		if f, isNum := v.(float64); isNum { // skips arrays like temperature_sensors
			gauge(ch, desc("nvme_"+strings.ToLower(k), "NVMe health log field "+k+"."), f, dev)
		}
	}
}

func main() {
	listen := flag.String("listen", ":9633", "listen address")
	flag.Parse()
	reg := prometheus.NewRegistry()
	reg.MustRegister(collector{})
	http.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	log.Printf("listening on %s", *listen)
	log.Fatal(http.ListenAndServe(*listen, nil))
}
