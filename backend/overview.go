package main

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type LoadPoint struct {
	Ts      int64   `json:"ts"`
	One     float64 `json:"one"`
	Five    float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
}
type SeriesPoint struct {
	Ts     int64     `json:"ts"`
	Values []float64 `json:"values"`
}

func (c *Collector) Devices() map[string][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	disks := make([]string, 0, len(c.diskRates))
	for k := range c.diskRates {
		disks = append(disks, k)
	}
	nets := make([]string, 0, len(c.netRates))
	for k := range c.netRates {
		nets = append(nets, k)
	}
	sort.Strings(disks)
	sort.Strings(nets)
	priority := func(list []string, main string) []string {
		out := make([]string, 0, len(list))
		if main != "" {
			if _, ok := c.diskRates[main]; ok {
				out = append(out, main)
			}
			if _, ok := c.netRates[main]; ok {
				out = append(out, main)
			}
		}
		for _, x := range list {
			if x != main {
				out = append(out, x)
			}
		}
		return out
	}
	return map[string][]string{
		"disks": priority(disks, c.metrics.DiskName),
		"nets":  priority(nets, c.metrics.NetName),
	}
}

func windowFor(rng string, stepSec int) (int64, int64, bool) {
	now := time.Now().UnixMilli()
	day := int64(86400000)
	switch rng {
	case "10m":
		return now - 10*60000, now, false
	case "1h":
		return now - 3600000, now, false
	case "1d":
		return now - day, now, true
	case "7d":
		return now - 7*day, now, true
	case "today":
		t := time.Now()
		start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).UnixMilli()
		return start, now, true
	case "yesterday":
		t := time.Now()
		start := time.Date(t.Year(), t.Month(), t.Day()-1, 0, 0, 0, 0, t.Location()).UnixMilli()
		return start, start + day, true
	case "custom":
		return now - 7*day, now, true
	default:
		step := stepSec
		if step < 5 {
			step = 5
		}
		return now - int64(step)*120*1000, now, false
	}
}

func pickWindow(sec, min []Sample, start, end int64, useMin bool, maxPts int) []Sample {
	src := sec
	if useMin && len(min) > 0 {
		src = min
	}
	out := make([]Sample, 0, maxPts)
	for _, s := range src {
		if s.Ts >= start && s.Ts <= end {
			out = append(out, s)
		}
	}
	if len(out) > maxPts {
		stride := len(out) / maxPts
		thinned := make([]Sample, 0, maxPts)
		for i := 0; i < len(out); i += stride {
			thinned = append(thinned, out[i])
		}
		last := out[len(out)-1]
		if thinned[len(thinned)-1].Ts != last.Ts {
			thinned = append(thinned, last)
		}
		return thinned
	}
	return out
}

func (c *Collector) History(rng string) []LoadPoint {
	c.mu.Lock()
	defer c.mu.Unlock()
	start, end, useMin := windowFor(rng, 5)
	arr := pickWindow(c.loadSec, c.loadMin, start, end, useMin, 150)
	out := make([]LoadPoint, 0, len(arr))
	for _, s := range arr {
		out = append(out, LoadPoint{Ts: s.Ts, One: s.One, Five: s.Five, Fifteen: s.Fifteen})
	}
	return out
}

func (c *Collector) Series(metric, rng, device, stepStr string) []SeriesPoint {
	stepSec, _ := strconv.Atoi(stepStr)
	start, end, useMin := windowFor(rng, stepSec)
	c.mu.Lock()
	defer c.mu.Unlock()

	var sec, min []Sample
	switch metric {
	case "cpu":
		sec, min = c.cpuSec, c.cpuMin
	case "mem":
		sec, min = c.memSec, c.memMin
	case "disk":
		if device == "" {
			device = c.metrics.DiskName
		}
		sec, min = c.diskSec[device], c.diskMin[device]
	case "net":
		if device == "" {
			device = c.metrics.NetName
		}
		sec, min = c.netSec[device], c.netMin[device]
	default:
		return []SeriesPoint{}
	}
	arr := pickWindow(sec, min, start, end, useMin, 150)
	out := make([]SeriesPoint, 0, len(arr))
	for _, s := range arr {
		var vals []float64
		switch metric {
		case "cpu":
			vals = []float64{s.CPU}
		case "mem":
			vals = []float64{s.Mem}
		case "disk":
			vals = []float64{s.DiskRead, s.DiskWrite}
		case "net":
			vals = []float64{s.NetRecv, s.NetSent}
		}
		out = append(out, SeriesPoint{Ts: s.Ts, Values: vals})
	}
	return out
}

func (c *Collector) Detail() map[string]interface{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.metrics
	mem := readMemInfo()
	parts := c.partitions
	var root *DiskPartition
	for i := range parts {
		if parts[i].Mount == "/" {
			root = &parts[i]
			break
		}
	}
	var diskObj map[string]interface{}
	var inodes map[string]interface{}
	var others []map[string]interface{}
	if root != nil {
		diskObj = map[string]interface{}{
			"mount": root.Mount, "device": root.Device, "filesystem": root.Filesystem,
			"total": root.Total, "used": root.Used, "free": root.Free, "percent": m.Disk.Percent,
		}
		inodes = map[string]interface{}{
			"total": root.Inodes,
			"used":  root.InodesUsed,
			"free":  root.Inodes - root.InodesUsed,
		}
		for _, p := range parts {
			if p.Mount != "/" {
				others = append(others, map[string]interface{}{
					"mount": p.Mount, "filesystem": p.Filesystem, "used": p.Used, "total": p.Total,
				})
			}
		}
	}
	if others == nil {
		others = []map[string]interface{}{}
	}
	running, totalProcs := procCounts()
	states := c.cpuStates
	if states == nil {
		states = []map[string]string{}
	}
	cores := c.cpuCores
	if cores == nil {
		cores = []float64{}
	}
	cpuTop := c.cpuTop
	if cpuTop == nil {
		cpuTop = []ProcessInfo{}
	}
	memTop := c.memTop
	if memTop == nil {
		memTop = []ProcessInfo{}
	}
	return map[string]interface{}{
		"cpus":          m.Cores,
		"cpuPercent":    m.CPU,
		"physicalCores": c.cpuInfo.PhysicalCores,
		"cpuSockets":    c.cpuInfo.Sockets,
		"cpuModel":      c.cpuInfo.Model,
		"load":          m.Load,
		"procsRunning":  running,
		"processCount":  totalProcs,
		"cpuStates":     states,
		"cpuCores":      cores,
		"cpuTop":        cpuTop,
		"memory": map[string]interface{}{
			"total":     mem.total,
			"used":      mem.used(),
			"free":      mem.free,
			"shared":    mem.shmem,
			"available": mem.avail,
			"buffers":   mem.buffers,
			"cached":    mem.cached + mem.sreclaim,
			"percent":   m.Memory.Percent,
		},
		"memoryTop":  memTop,
		"disk":       diskObj,
		"inodes":     inodes,
		"partitions": others,
	}
}

func procCounts() (int, int) {
	b, err := os.ReadFile("/proc/loadavg")
	running := 0
	if err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 4 {
			parts := strings.Split(f[3], "/")
			if len(parts) == 2 {
				running, _ = strconv.Atoi(parts[0])
			}
		}
	}
	total := 0
	if entries, err := os.ReadDir("/proc"); err == nil {
		for _, e := range entries {
			if _, err := strconv.Atoi(e.Name()); err == nil {
				total++
			}
		}
	}
	return running, total
}
