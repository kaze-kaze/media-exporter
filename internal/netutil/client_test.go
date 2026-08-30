package netutil

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestReadBodyEnforcesLimit(t *testing.T) {
	resp := &http.Response{
		Body: io.NopCloser(strings.NewReader(strings.Repeat("x", MaxResponseBytes+1))),
	}
	if _, err := ReadBody(resp); err == nil {
		t.Fatal("ReadBody accepted an oversized response")
	}
}
