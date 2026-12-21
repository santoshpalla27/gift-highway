package main

import (
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"testing"
)

type dockerTestTransport func(*http.Request) (*http.Response, error)

func (f dockerTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCollectErrorsIncludesStoppedContainers(t *testing.T) {
	const stopped = "aaaaaaaaaaaa"
	const running = "bbbbbbbbbbbb"
	original := sharedDockerClient
	t.Cleanup(func() { sharedDockerClient = original })
	sharedDockerClient = &http.Client{Transport: dockerTestTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/v1.43/containers/json":
			if r.URL.Query().Get("all") != "1" {
				t.Fatal("container list must include stopped containers")
			}
			body = `[{"Id":"` + stopped + `","Names":["/stopped"],"State":"exited"},{"Id":"` + running + `","Names":["/running"],"State":"running"}]`
		case "/v1.43/containers/" + stopped + "/logs":
			body = dockerTestLogFrame("2026-12-21T10:00:02Z fatal: worker crashed\n")
		case "/v1.43/containers/" + running + "/logs":
			body = dockerTestLogFrame("2026-12-21T10:00:01Z error: transient failure\n")
		default:
			t.Fatalf("unexpected Docker request %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	scan, err := collectErrors()
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Lines) != 2 || scan.Lines[0].ContainerID != running || scan.Lines[1].ContainerID != stopped || len(scan.Unavailable) != 0 {
		t.Fatalf("expected both containers, with the newer crash last: %+v", scan)
	}
}

func TestDockerCollectionReportsMissingData(t *testing.T) {
	original := sharedDockerClient
	t.Cleanup(func() { sharedDockerClient = original })
	sharedDockerClient = &http.Client{Transport: dockerTestTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		status := http.StatusOK
		switch r.URL.Path {
		case "/v1.43/containers/json":
			body = `[{"Id":"a","Names":["/unavailable"],"State":"running"},{"Id":"b","Names":["/available"],"State":"running"}]`
		case "/v1.43/containers/a/logs", "/v1.43/containers/a/stats":
			status = http.StatusInternalServerError
			body = `{"message":"unavailable"}`
		case "/v1.43/containers/b/logs":
			body = "2026-12-21T10:00:02Z error: TTY worker crashed\n"
		case "/v1.43/containers/b/stats":
			body = `{"memory_stats":{"usage":0,"limit":1024}}`
		default:
			t.Errorf("unexpected Docker request %s", r.URL)
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	scan, err := collectErrors()
	if err != nil || len(scan.Unavailable) != 1 || scan.Unavailable[0] != "unavailable" || len(scan.Lines) != 1 {
		t.Fatalf("expected a partial scan with the available TTY log, got %+v (%v)", scan, err)
	}
	stats, err := collectContainers()
	if err != nil || len(stats) != 2 || !stats[0].StatsUnavailable || stats[1].StatsUnavailable || stats[1].MemUsed != 0 {
		t.Fatalf("expected missing stats to be distinct from zero stats, got %+v (%v)", stats, err)
	}
}

func dockerTestLogFrame(line string) string {
	frame := make([]byte, 8)
	frame[0] = 2
	binary.BigEndian.PutUint32(frame[4:], uint32(len(line)))
	return string(frame) + line
}
