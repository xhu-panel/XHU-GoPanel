package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type LoadAvg struct {
	One    float64 `json:"one"`
	Five   float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
}
type MemoryStat struct {
	Used    float64 `json:"used"`
	Total   float64 `json:"total"`
	Percent float64 `json:"percent"`
}
type DiskStat struct {
	Used    float64 `json:"used"`
	Total   float64 `json:"total"`
	Percent float64 `json:"percent"`
}
type Metrics struct {
	Cores     int        `json:"cores"`
	Load      LoadAvg    `json:"load"`
	CPU       float64    `json:"cpu"`
	Memory    MemoryStat `json:"memory"`
	Disk      DiskStat   `json:"disk"`
	DiskRead  float64    `json:"diskRead"`
	DiskWrite float64    `json:"diskWrite"`
	NetRecv   float64    `json:"netRecv"`
	NetSent   float64    `json:"netSent"`
	DiskName  string     `json:"diskName"`
	NetName   string     `json:"netName"`
}

type Sample struct {
	Ts        int64   `json:"ts"`
	One       float64 `json:"one"`
	Five      float64 `json:"five"`
	Fifteen   float64 `json:"fifteen"`
	CPU       float64 `json:"cpu"`
	Mem       float64 `json:"mem"`
	DiskRead  float64 `json:"diskRead"`
	DiskWrite float64 `json:"diskWrite"`
	NetRecv   float64 `json:"netRecv"`
	NetSent   float64 `json:"netSent"`
}

type cpuStateSample struct {
	user, nice, system, idle, iowait, irq, softirq, steal float64
}
type cpuInfo struct {
	Model          string
	Sockets        int
	PhysicalCores  int
	LogicalCores   int
}
type DiskPartition struct {
	Mount      string
	Device     string
	Filesystem string
	Total      uint64
	Used       uint64
	Free       uint64
	Inodes     uint64
	InodesUsed uint64
}
type ProcessInfo struct {
	Pid         int     `json:"pid"`
	Name        string  `json:"name"`
	CPU         float64 `json:"cpu"`
	MemoryBytes uint64  `json:"memoryBytes"`
}

type Collector struct {
	mu sync.Mutex

	lastTick   time.Time
	lastStates cpuStateSample
	lastCore   []cpuStateSample
	lastDisk   map[string][2]uint64
	lastNet    map[string][2]uint64
	diskRates  map[string][2]float64
	netRates   map[string][2]float64
	lastProc   map[int]uint64

	metrics    Metrics
	cpuInfo    cpuInfo
	partitions []DiskPartition
	cpuStates  []map[string]string
	cpuCores   []float64
	cpuTop     []ProcessInfo
	memTop     []ProcessInfo

	// 秒级缓冲（最近 3 小时）与分钟级缓冲（最近 8 天）
	loadSec  []Sample
	cpuSec   []Sample
	memSec   []Sample
	diskSec  map[string][]Sample
	netSec   map[string][]Sample
	loadMin  []Sample
	cpuMin   []Sample
	memMin   []Sample
	diskMin  map[string][]Sample
	netMin   map[string][]Sample
	lastMin  int64
}

const (
	secKeep = 3 * 3600
	minKeep = 8 * 24 * 60
)

func NewCollector() *Collector {
	c := &Collector{
		lastDisk:   map[string][2]uint64{},
		lastNet:    map[string][2]uint64{},
		diskRates:  map[string][2]float64{},
		netRates:   map[string][2]float64{},
		lastProc:   map[int]uint64{},
		diskSec:    map[string][]Sample{},
		netSec:     map[string][]Sample{},
		diskMin:    map[string][]Sample{},
		netMin:     map[string][]Sample{},
		cpuInfo:    readCPUInfo(),
		partitions: readPartitions(),
	}
	c.metrics.Cores = c.cpuInfo.LogicalCores
	if c.metrics.Cores <= 0 {
		c.metrics.Cores = 1
	}
	c.tick()
	return c
}

func (c *Collector) Start() {
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			c.tick()
		}
	}()
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for range t.C {
			c.cpuInfo = readCPUInfo()
			c.partitions = readPartitions()
		}
	}()
}

func (c *Collector) tick() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	dt := now.Sub(c.lastTick).Seconds()
	if dt <= 0 || dt > 30 {
		dt = 1
	}
	states, cores := readCPUStat()
	total, idle := stateTotal(states)
	var cpuPct float64
	var statesList []map[string]string
	var coreList []float64
	if c.lastTick.IsZero() {
		coreList = make([]float64, len(cores))
	} else {
		dTotal := total - c.lastStates.total()
		dIdle := idle - c.lastStates.idleTotal()
		if dTotal > 0 {
			cpuPct = (dTotal - dIdle) / dTotal * 100
			st := []struct {
				name string
				val  float64
			}{
				{"用户态", states.user - c.lastStates.user},
				{"系统态", states.system - c.lastStates.system},
				{"IO 等待", states.iowait - c.lastStates.iowait},
				{"空闲", states.idle - c.lastStates.idle},
				{"硬中断", states.irq - c.lastStates.irq},
				{"软中断", states.softirq - c.lastStates.softirq},
				{"nice", states.nice - c.lastStates.nice},
				{"steal", states.steal - c.lastStates.steal},
			}
			statesList = make([]map[string]string, 0, len(st))
			for _, x := range st {
				v := x.val / dTotal * 100
				if v < 0 {
					v = 0
				}
				statesList = append(statesList, map[string]string{"label": x.name, "value": fmt.Sprintf("%.1f%%", v)})
			}
		}
		for i, s := range cores {
			if i < len(c.lastCore) {
				ct, ci := stateTotal(s)
				dct := ct - c.lastCore[i].total()
				dci := ci - c.lastCore[i].idleTotal()
				if dct > 0 {
					coreList = append(coreList, clamp((dct-dci)/dct*100, 0, 100))
				} else {
					coreList = append(coreList, 0)
				}
			} else {
				coreList = append(coreList, 0)
			}
		}
	}
	c.lastStates = states
	c.lastCore = cores
	c.cpuStates = statesList
	c.cpuCores = coreList
	c.metrics.CPU = round(cpuPct, 1)

	load := readLoadAvg()
	c.metrics.Load = load

	mem := readMemInfo()
	c.metrics.Memory = MemoryStat{
		Used:    round(float64(mem.used())/float64(1<<30), 2),
		Total:   round(float64(mem.total)/float64(1<<30), 2),
		Percent: round(float64(mem.used())/float64(mem.total)*100, 1),
	}

	parts := c.partitions
	var root *DiskPartition
	for i := range parts {
		if parts[i].Mount == "/" {
			root = &parts[i]
			break
		}
	}
	if root != nil {
		c.metrics.Disk = DiskStat{
			Used:    round(float64(root.Used)/float64(1<<30), 2),
			Total:   round(float64(root.Total)/float64(1<<30), 2),
			Percent: round(float64(root.Used)/float64(root.Total)*100, 1),
		}
		c.metrics.DiskName = strings.TrimPrefix(root.Device, "/dev/")
	}
	if c.metrics.DiskName == "" {
		c.metrics.DiskName = "vda1"
	}

	if c.cpuInfo.LogicalCores > 0 {
		c.metrics.Cores = c.cpuInfo.LogicalCores
	}
	diskRates := readDiskRates()
	netRates := readNetRates()
	for dev, cur := range diskRates {
		var rd, wr float64
		if prev, ok := c.lastDisk[dev]; ok && !c.lastTick.IsZero() {
			rd = round(float64(signedDelta(cur[0], prev[0]))*512/1024/1024/dt, 2)
			wr = round(float64(signedDelta(cur[1], prev[1]))*512/1024/1024/dt, 2)
		}
		c.diskRates[dev] = [2]float64{rd, wr}
	}
	for iface, cur := range netRates {
		var rx, tx float64
		if prev, ok := c.lastNet[iface]; ok && !c.lastTick.IsZero() {
			rx = round(float64(signedDelta(cur[0], prev[0]))/1024/dt, 2)
			tx = round(float64(signedDelta(cur[1], prev[1]))/1024/dt, 2)
		}
		c.netRates[iface] = [2]float64{rx, tx}
	}
	if r, ok := c.diskRates[c.metrics.DiskName]; ok {
		c.metrics.DiskRead, c.metrics.DiskWrite = r[0], r[1]
	}
	if c.metrics.NetName == "" {
		for iface := range netRates {
			if iface != "lo" {
				c.metrics.NetName = iface
				break
			}
		}
	}
	if r, ok := c.netRates[c.metrics.NetName]; ok {
		c.metrics.NetRecv, c.metrics.NetSent = r[0], r[1]
	}
	c.lastDisk = diskRates
	c.lastNet = netRates

	c.cpuTop, c.memTop = c.readProcesses(dt)

	s := Sample{
		Ts:        now.UnixMilli(),
		One:       load.One,
		Five:      load.Five,
		Fifteen:   load.Fifteen,
		CPU:       c.metrics.CPU,
		Mem:       c.metrics.Memory.Percent,
		DiskRead:  c.metrics.DiskRead,
		DiskWrite: c.metrics.DiskWrite,
		NetRecv:   c.metrics.NetRecv,
		NetSent:   c.metrics.NetSent,
	}
	c.loadSec = append(c.loadSec, s)
	c.cpuSec = append(c.cpuSec, s)
	c.memSec = append(c.memSec, s)
	for dev, rate := range c.diskRates {
		ds := s
		ds.DiskRead, ds.DiskWrite = rate[0], rate[1]
		c.appendDeviceSample(c.diskSec, dev, ds)
	}
	for iface, rate := range c.netRates {
		ns := s
		ns.NetRecv, ns.NetSent = rate[0], rate[1]
		c.appendDeviceSample(c.netSec, iface, ns)
	}
	c.trimSec()
	minute := now.Unix() / 60
	if minute != c.lastMin {
		c.lastMin = minute
		c.loadMin = append(c.loadMin, s)
		c.cpuMin = append(c.cpuMin, s)
		c.memMin = append(c.memMin, s)
		for dev, rate := range c.diskRates {
			ds := s
			ds.DiskRead, ds.DiskWrite = rate[0], rate[1]
			c.diskMin[dev] = trimRight(append(c.diskMin[dev], ds), minKeep)
		}
		for iface, rate := range c.netRates {
			ns := s
			ns.NetRecv, ns.NetSent = rate[0], rate[1]
			c.netMin[iface] = trimRight(append(c.netMin[iface], ns), minKeep)
		}
		c.loadMin = trimRight(c.loadMin, minKeep)
		c.cpuMin = trimRight(c.cpuMin, minKeep)
		c.memMin = trimRight(c.memMin, minKeep)
	}
	c.lastTick = now
}

func (c *Collector) appendDeviceSample(m map[string][]Sample, dev string, s Sample) {
	if dev == "" {
		return
	}
	m[dev] = append(m[dev], s)
	if len(m[dev]) > secKeep+100 {
		m[dev] = trimRight(m[dev], secKeep)
	}
}
func (c *Collector) trimSec() {
	c.loadSec = trimRight(c.loadSec, secKeep)
	c.cpuSec = trimRight(c.cpuSec, secKeep)
	c.memSec = trimRight(c.memSec, secKeep)
	for k, arr := range c.diskSec {
		c.diskSec[k] = trimRight(arr, secKeep)
	}
	for k, arr := range c.netSec {
		c.netSec[k] = trimRight(arr, secKeep)
	}
}
func trimRight(arr []Sample, max int) []Sample {
	if len(arr) <= max {
		return arr
	}
	return arr[len(arr)-max:]
}

func (c *Collector) Snapshot() (Metrics, Sample) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.metrics
	s := Sample{}
	if n := len(c.loadSec); n > 0 {
		s = c.loadSec[n-1]
	}
	return m, s
}
func (c *Collector) Metrics() Metrics {
	m, _ := c.Snapshot()
	return m
}

func stateTotal(s cpuStateSample) (float64, float64) {
	return s.user + s.nice + s.system + s.idle + s.iowait + s.irq + s.softirq + s.steal, s.idle + s.iowait
}
func (s cpuStateSample) total() float64 {
	t, _ := stateTotal(s)
	return t
}
func (s cpuStateSample) idleTotal() float64 {
	_, i := stateTotal(s)
	return i
}
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func round(v float64, d int) float64 {
	p := 1.0
	for i := 0; i < d; i++ {
		p *= 10
	}
	return float64(int(v*p+0.5)) / p
}
func signedDelta(a, b uint64) int64 { return int64(a) - int64(b) }

func readCPUStat() (cpuStateSample, []cpuStateSample) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuStateSample{}, nil
	}
	defer f.Close()
	var total cpuStateSample
	var cores []cpuStateSample
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "cpu") {
			break
		}
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}
		v := func(i int) float64 { n, _ := strconv.ParseFloat(fields[i], 64); return n }
		s := cpuStateSample{v(1), v(2), v(3), v(4), v(5), v(6), v(7), v(8)}
		if fields[0] == "cpu" {
			total = s
		} else {
			cores = append(cores, s)
		}
	}
	return total, cores
}

func readLoadAvg() LoadAvg {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return LoadAvg{}
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return LoadAvg{}
	}
	p := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return round(v, 2) }
	return LoadAvg{p(f[0]), p(f[1]), p(f[2])}
}

type memRaw struct{ total, free, avail, buffers, cached, shmem, sreclaim uint64 }

func readMemInfo() memRaw {
	var m memRaw
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(f[1], 10, 64)
		v *= 1024
		switch f[0] {
		case "MemTotal:":
			m.total = v
		case "MemFree:":
			m.free = v
		case "MemAvailable:":
			m.avail = v
		case "Buffers:":
			m.buffers = v
		case "Cached:":
			m.cached = v
		case "Shmem:":
			m.shmem = v
		case "SReclaimable:":
			m.sreclaim = v
		}
	}
	return m
}
func (m memRaw) used() uint64 {
	u := m.total - m.free - m.buffers - m.cached - m.sreclaim
	if u > m.total {
		u = m.total
	}
	return u
}

func readDiskRates() map[string][2]uint64 {
	out := map[string][2]uint64{}
	b, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		name := f[2]
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "dm-") {
			continue
		}
		rd, _ := strconv.ParseUint(f[5], 10, 64)
		wr, _ := strconv.ParseUint(f[9], 10, 64)
		out[name] = [2]uint64{rd, wr}
	}
	return out
}

func readNetRates() map[string][2]uint64 {
	out := map[string][2]uint64{}
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		name := strings.TrimSpace(line[:i])
		f := strings.Fields(line[i+1:])
		if len(f) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		out[name] = [2]uint64{rx, tx}
	}
	return out
}

func readCPUInfo() cpuInfo {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return cpuInfo{}
	}
	info := cpuInfo{}
	sockets := map[string]bool{}
	cores := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		switch k {
		case "model name":
			if info.Model == "" {
				info.Model = v
			}
		case "processor":
			info.LogicalCores++
		case "physical id":
			sockets[v] = true
		case "core id":
			cores[v] = true
		}
	}
	info.Sockets = len(sockets)
	if info.Sockets == 0 {
		info.Sockets = 1
	}
	info.PhysicalCores = len(cores)
	if info.PhysicalCores == 0 {
		info.PhysicalCores = info.LogicalCores
	}
	return info
}

func readPartitions() []DiskPartition {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	allowed := map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true, "vfat": true, "btrfs": true, "ntfs": true, "tmpfs": true}
	var out []DiskPartition
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || !allowed[f[2]] || seen[f[1]] {
			continue
		}
		if strings.HasPrefix(f[1], "/proc") || strings.HasPrefix(f[1], "/sys") || strings.HasPrefix(f[1], "/dev") || strings.HasPrefix(f[1], "/run") {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(f[1], &st); err != nil {
			continue
		}
		bs := uint64(st.Bsize)
		total := st.Blocks * bs
		free := st.Bfree * bs
		used := uint64(0)
		if total > free {
			used = total - free
		}
		inodesUsed := uint64(0)
		if st.Files > st.Ffree {
			inodesUsed = st.Files - st.Ffree
		}
		dev := f[0]
		if strings.HasPrefix(dev, "/dev/") {
			dev = strings.TrimPrefix(dev, "/dev/")
			if real, err := filepath.EvalSymlinks(f[0]); err == nil {
				dev = strings.TrimPrefix(real, "/dev/")
			}
		}
		seen[f[1]] = true
		out = append(out, DiskPartition{
			Mount: f[1], Device: dev, Filesystem: f[2],
			Total: total, Used: used, Free: free,
			Inodes: st.Files, InodesUsed: inodesUsed,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mount == "/" {
			return true
		}
		if out[j].Mount == "/" {
			return false
		}
		return out[i].Mount < out[j].Mount
	})
	return out
}

func (c *Collector) readProcesses(dt float64) (cpuTop, memTop []ProcessInfo) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	cur := map[int]uint64{}
	pageSize := uint64(os.Getpagesize())
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		s := string(b)
		rp := strings.LastIndex(s, ")")
		if rp < 0 {
			continue
		}
		name := ""
		if lp := strings.Index(s, "("); lp >= 0 && lp < rp {
			name = s[lp+1 : rp]
		}
		f := strings.Fields(s[rp+1:])
		if len(f) < 22 {
			continue
		}
		ut, _ := strconv.ParseUint(f[11], 10, 64)
		st, _ := strconv.ParseUint(f[12], 10, 64)
		rss, _ := strconv.ParseUint(f[21], 10, 64)
		ticks := ut + st
		cur[pid] = ticks
		cpuPct := 0.0
		if prev, ok := c.lastProc[pid]; ok && dt > 0 {
			cpuPct = clamp(float64(signedDelta(ticks, prev))/(dt*100)*100, 0, float64(100*c.metrics.Cores))
		}
		info := ProcessInfo{Pid: pid, Name: name, CPU: round(cpuPct, 1), MemoryBytes: rss * pageSize}
		cpuTop = append(cpuTop, info)
		memTop = append(memTop, info)
	}
	c.lastProc = cur
	sort.Slice(cpuTop, func(i, j int) bool { return cpuTop[i].CPU > cpuTop[j].CPU })
	sort.Slice(memTop, func(i, j int) bool { return memTop[i].MemoryBytes > memTop[j].MemoryBytes })
	if len(cpuTop) > 5 {
		cpuTop = cpuTop[:5]
	}
	if len(memTop) > 5 {
		memTop = memTop[:5]
	}
	return
}

func cronCount() int {
	b, err := os.ReadFile("/etc/crontab")
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			n++
		}
	}
	dir := "/etc/cron.d"
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				n++
			}
		}
	}
	return n
}
