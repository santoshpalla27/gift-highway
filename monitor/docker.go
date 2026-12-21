package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const dockerAPI = "http://localhost/v1.43"

// sharedDockerClient is a package-level singleton that reuses Unix socket connections.
var sharedDockerClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/docker.sock")
		},
		MaxIdleConns:    10,
		IdleConnTimeout: 30 * time.Second,
	},
}

// dockerClient returns the shared Docker HTTP client.
func dockerClient() *http.Client {
	return sharedDockerClient
}

// ── Types decoded from the Docker REST API ───────────────────────────────────

type dockerContainer struct {
	ID      string   `json:"Id"`
	Names   []string `json:"Names"`
	Image   string   `json:"Image"`
	State   string   `json:"State"`
	Status  string   `json:"Status"`
	Created int64    `json:"Created"`
}

type dockerStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs  uint32 `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
	BlkioStats struct {
		IoServiceBytesRecursive []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
}

// ── Public API ───────────────────────────────────────────────────────────────

type ContainerStat struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Image            string  `json:"image"`
	State            string  `json:"state"`
	Status           string  `json:"status"`
	CPUPercent       float64 `json:"cpu_percent"`
	MemUsed          uint64  `json:"mem_used"`
	MemLimit         uint64  `json:"mem_limit"`
	MemPercent       float64 `json:"mem_percent"`
	DiskRead         uint64  `json:"disk_read"`
	DiskWrite        uint64  `json:"disk_write"`
	NetRx            uint64  `json:"net_rx"`
	NetTx            uint64  `json:"net_tx"`
	Created          int64   `json:"created"`
	StatsUnavailable bool    `json:"stats_unavailable,omitempty"`
}

type VolumeStat struct {
	Name  string `json:"name"`
	Links int    `json:"links"`
	Size  int64  `json:"size"`
}

func collectVolumes() ([]VolumeStat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := dockerGet(ctx, "/system/df")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var state struct {
		Volumes []struct {
			Name      string `json:"Name"`
			UsageData *struct {
				RefCount *int   `json:"RefCount"`
				Size     *int64 `json:"Size"`
			} `json:"UsageData"`
		} `json:"Volumes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		return nil, err
	}

	out := make([]VolumeStat, 0, len(state.Volumes))
	for _, v := range state.Volumes {
		stat := VolumeStat{Name: v.Name, Links: -1, Size: -1}
		if v.UsageData != nil {
			if v.UsageData.RefCount != nil {
				stat.Links = *v.UsageData.RefCount
			}
			if v.UsageData.Size != nil {
				stat.Size = *v.UsageData.Size
			}
		}
		out = append(out, stat)
	}
	return out, nil
}

func collectContainers() ([]ContainerStat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	list, err := listContainers(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]ContainerStat, len(list))
	forEachContainer(len(list), func(i int) {
		c := list[i]
		cs := ContainerStat{
			ID:      c.shortID(),
			Name:    c.name(),
			Image:   c.Image,
			State:   c.State,
			Status:  c.Status,
			Created: c.Created,
		}
		if c.State == "running" {
			statsCtx, stop := context.WithTimeout(ctx, 3*time.Second)
			raw, err := getContainerStats(statsCtx, c.ID)
			stop()
			if err == nil {
				cs.CPUPercent = raw.cpu
				cs.MemUsed = raw.memUsed
				cs.MemLimit = raw.memLimit
				cs.MemPercent = raw.memPct
				cs.DiskRead = raw.diskRead
				cs.DiskWrite = raw.diskWrite
				cs.NetRx = raw.netRx
				cs.NetTx = raw.netTx
			} else {
				cs.StatsUnavailable = true
			}
		}
		out[i] = cs
	})
	return out, nil
}

func dockerGet(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dockerAPI+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := dockerClient().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("Docker returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func listContainers(ctx context.Context) ([]dockerContainer, error) {
	resp, err := dockerGet(ctx, "/containers/json?all=1")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var list []dockerContainer
	err = json.NewDecoder(resp.Body).Decode(&list)
	return list, err
}

func (c dockerContainer) shortID() string {
	return c.ID[:min(12, len(c.ID))]
}

func (c dockerContainer) name() string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	return c.shortID()
}

func forEachContainer(count int, collect func(int)) {
	jobs := make(chan int, count)
	for i := range count {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(4, count) {
		workers.Go(func() {
			for i := range jobs {
				collect(i)
			}
		})
	}
	workers.Wait()
}

func fetchLogs(ctx context.Context, id string, tail int) ([]string, error) {
	path := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=%d&timestamps=1", id, tail)
	resp, err := dockerGet(ctx, path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	const maxLogBytes = 512 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxLogBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxLogBytes {
		return nil, fmt.Errorf("Docker log response exceeds %d KiB", maxLogBytes/1024)
	}
	return parseDockerLogs(body), nil
}

// ── Helpers ──────────────────────────────────────────────────────────────────

type rawStat struct {
	cpu       float64
	memUsed   uint64
	memLimit  uint64
	memPct    float64
	netRx     uint64
	netTx     uint64
	diskRead  uint64
	diskWrite uint64
}

func getContainerStats(ctx context.Context, id string) (rawStat, error) {
	resp, err := dockerGet(ctx, fmt.Sprintf("/containers/%s/stats?stream=0", id))
	if err != nil {
		return rawStat{}, err
	}
	defer resp.Body.Close()

	var v dockerStats
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return rawStat{}, err
	}

	// CPU %
	cpuDelta := float64(v.CPUStats.CPUUsage.TotalUsage) - float64(v.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(v.CPUStats.SystemUsage) - float64(v.PreCPUStats.SystemUsage)
	numCPU := float64(v.CPUStats.OnlineCPUs)
	if numCPU == 0 {
		numCPU = float64(len(v.CPUStats.CPUUsage.PercpuUsage))
	}
	var cpuPct float64
	if sysDelta > 0 && cpuDelta > 0 {
		cpuPct = (cpuDelta / sysDelta) * numCPU * 100.0
	}

	// Memory — cgroups v1: "cache", cgroups v2: "inactive_file"
	cache := v.MemoryStats.Stats["cache"]
	if cache == 0 {
		cache = v.MemoryStats.Stats["inactive_file"]
	}
	memUsed := v.MemoryStats.Usage
	if cache < memUsed {
		memUsed -= cache
	}
	memLimit := v.MemoryStats.Limit
	if memLimit == 0 {
		return rawStat{}, fmt.Errorf("Docker did not return a memory limit")
	}
	memPct := float64(memUsed) / float64(memLimit) * 100

	// Network I/O
	var rx, tx uint64
	for _, n := range v.Networks {
		rx += n.RxBytes
		tx += n.TxBytes
	}

	// Disk I/O
	var diskRead, diskWrite uint64
	for _, blk := range v.BlkioStats.IoServiceBytesRecursive {
		op := strings.ToLower(blk.Op)
		if op == "read" {
			diskRead += blk.Value
		} else if op == "write" {
			diskWrite += blk.Value
		}
	}

	return rawStat{
		cpu:       r2(cpuPct),
		memUsed:   memUsed,
		memLimit:  memLimit,
		memPct:    r2(memPct),
		netRx:     rx,
		netTx:     tx,
		diskRead:  diskRead,
		diskWrite: diskWrite,
	}, nil
}

// ── Error collection ─────────────────────────────────────────────────────────

type ErrorLine struct {
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
	Line          string `json:"line"`
	occurredAt    time.Time
}

var errorKeywords = []string{"error", "panic", "fatal", "exception", "traceback", "critical"}

type ErrorScan struct {
	Lines       []ErrorLine `json:"lines"`
	Containers  []string    `json:"containers"`
	Unavailable []string    `json:"unavailable"`
}

func collectErrors() (ErrorScan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	list, err := listContainers(ctx)
	if err != nil {
		return ErrorScan{}, err
	}

	type logResult struct {
		lines  []ErrorLine
		failed bool
	}
	results := make([]logResult, len(list))
	forEachContainer(len(list), func(i int) {
		c := list[i]
		logCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		lines, err := fetchLogs(logCtx, c.ID, 500)
		stop()
		if err != nil {
			results[i].failed = true
			return
		}
		for _, line := range lines {
			lower := strings.ToLower(line)
			for _, kw := range errorKeywords {
				if strings.Contains(lower, kw) {
					timestamp, _, _ := strings.Cut(line, " ")
					occurredAt, _ := time.Parse(time.RFC3339Nano, timestamp)
					results[i].lines = append(results[i].lines, ErrorLine{
						ContainerID:   c.shortID(),
						ContainerName: c.name(),
						Line:          line,
						occurredAt:    occurredAt,
					})
					break
				}
			}
		}
	})
	out := ErrorScan{Lines: []ErrorLine{}, Containers: []string{}, Unavailable: []string{}}
	for i, c := range list {
		name := c.name()
		out.Containers = append(out.Containers, name)
		if results[i].failed {
			out.Unavailable = append(out.Unavailable, name)
		}
		out.Lines = append(out.Lines, results[i].lines...)
	}
	sort.SliceStable(out.Lines, func(i, j int) bool {
		return out.Lines[i].occurredAt.Before(out.Lines[j].occurredAt)
	})
	return out, nil
}

// parseDockerLogs strips Docker's 8-byte multiplexing frame headers from log output.
// Frame format: [stream(1)] [0 0 0] [size(4 big-endian)] [payload...]
func parseDockerLogs(data []byte) []string {
	if len(data) > 0 && data[0] > 2 {
		// Docker sends plain text for containers started with a TTY.
		return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	var lines []string
	i := 0
	for i+8 <= len(data) {
		size := int(data[i+4])<<24 | int(data[i+5])<<16 | int(data[i+6])<<8 | int(data[i+7])
		i += 8
		end := i + size
		if end > len(data) {
			end = len(data)
		}
		chunk := strings.TrimRight(string(data[i:end]), "\n")
		i = end
		for _, line := range strings.Split(chunk, "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	if len(lines) == 0 {
		return []string{}
	}
	return lines
}
