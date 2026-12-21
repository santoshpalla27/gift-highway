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

	lines, err := collectErrors()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].ContainerID != running || lines[1].ContainerID != stopped {
		t.Fatalf("expected both containers, with the newer crash last: %+v", lines)
	}
}

func dockerTestLogFrame(line string) string {
	frame := make([]byte, 8)
	frame[0] = 2
	binary.BigEndian.PutUint32(frame[4:], uint32(len(line)))
	return string(frame) + line
}
