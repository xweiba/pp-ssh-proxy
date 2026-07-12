package router

import "testing"

func TestNormalizeDomainFullHost(t *testing.T) {
	tests := map[string]string{
		"www.youtube.com":                   "www.youtube.com",
		"m.youtube.com":                     "m.youtube.com",
		"rr2---sn-i3b7knsl.googlevideo.com": "rr2---sn-i3b7knsl.googlevideo.com",
		"www.google.com":                    "www.google.com",
		"x.com":                             "x.com",
		"www.bbc.co.uk":                     "www.bbc.co.uk",
		"127.0.0.1":                         "127.0.0.1",
		"localhost":                         "localhost",
		"[2001:4860:4860::8888]":            "2001:4860:4860::8888",
		"https://www.youtube.com/watch?v=anything": "www.youtube.com",
	}
	for in, want := range tests {
		if got := NormalizeDomain(in); got != want {
			t.Fatalf("NormalizeDomain(%q)=%q want %q", in, got, want)
		}
	}
}
