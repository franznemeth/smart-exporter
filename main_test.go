package main

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type fixed struct{ dev, out string }

func (fixed) Describe(chan<- *prometheus.Desc)      {}
func (f fixed) Collect(ch chan<- prometheus.Metric) { collectDevice(ch, f.dev, []byte(f.out)) }

func check(t *testing.T, c prometheus.Collector, want string, names ...string) {
	t.Helper()
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), names...); err != nil {
		t.Error(err)
	}
}

func TestATA(t *testing.T) {
	c := fixed{"/dev/sda", `{"smartctl":{"exit_status":0},"model_name":"Disk","serial_number":"S1","firmware_version":"F1",
		"smart_status":{"passed":true},"temperature":{"current":34},"power_on_time":{"hours":1000},
		"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","value":100,"worst":100,"thresh":10,"raw":{"value":3}}]}}`}
	check(t, c, `
# HELP smart_ata_attribute_raw_value ATA SMART attribute raw value.
# TYPE smart_ata_attribute_raw_value gauge
smart_ata_attribute_raw_value{device="/dev/sda",id="5",name="Reallocated_Sector_Ct"} 3
# HELP smart_device_smart_passed 1 if the overall SMART health self-assessment passed.
# TYPE smart_device_smart_passed gauge
smart_device_smart_passed{device="/dev/sda"} 1
# HELP smart_device_temperature_celsius Current device temperature.
# TYPE smart_device_temperature_celsius gauge
smart_device_temperature_celsius{device="/dev/sda"} 34
`, "smart_ata_attribute_raw_value", "smart_device_smart_passed", "smart_device_temperature_celsius")
}

func TestNVMe(t *testing.T) {
	c := fixed{"/dev/nvme0", `{"smartctl":{"exit_status":4},"nvme_smart_health_information_log":{"percentage_used":7,"temperature_sensors":[30,40]}}`}
	check(t, c, `
# HELP smart_nvme_percentage_used NVMe health log field percentage_used.
# TYPE smart_nvme_percentage_used gauge
smart_nvme_percentage_used{device="/dev/nvme0"} 7
# HELP smart_device_up 1 if smartctl could read the device.
# TYPE smart_device_up gauge
smart_device_up{device="/dev/nvme0"} 1
`, "smart_nvme_percentage_used", "smart_device_up")
}

func TestStandby(t *testing.T) {
	c := fixed{"/dev/sdc", `{"smartctl":{"exit_status":255},"power_mode":{"name":"STANDBY"}}`}
	check(t, c, `
# HELP smart_device_standby 1 if the disk was asleep and skipped to avoid spinning it up; other metrics are absent then.
# TYPE smart_device_standby gauge
smart_device_standby{device="/dev/sdc"} 1
# HELP smart_device_up 1 if smartctl could read the device.
# TYPE smart_device_up gauge
smart_device_up{device="/dev/sdc"} 1
`)
}

func TestUnreadable(t *testing.T) {
	check(t, fixed{"/dev/sdb", `{"smartctl":{"exit_status":2}}`}, `
# HELP smart_device_up 1 if smartctl could read the device.
# TYPE smart_device_up gauge
smart_device_up{device="/dev/sdb"} 0
`, "smart_device_up")
	if n := testutil.CollectAndCount(fixed{"/dev/sdb", `garbage`}); n != 2 {
		t.Errorf("garbage output: want only device_up and device_standby, got %d metrics", n)
	}
}
