// Copyright 2026 The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"strings"

	"github.com/lib/pq"
)

// normalizeConnectionString returns a URL connection string whose password
// lib/pq can read even when the password holds characters that are not allowed
// unescaped in the userinfo of a URL, such as ^, #, ?, /, `, % or [.
//
// A string that lib/pq already parses is returned unchanged, and so is a
// keyword/value connection string or a URL without a password. Percent
// sequences that are already valid (%23 for example) are kept, so a password
// that was percent-encoded by hand keeps its meaning.
func normalizeConnectionString(conn string) string {
	if _, err := pq.NewConnector(conn); err == nil {
		return conn
	}

	var rest string
	switch {
	case strings.HasPrefix(conn, "postgresql://"):
		rest = conn[len("postgresql://"):]
	case strings.HasPrefix(conn, "postgres://"):
		rest = conn[len("postgres://"):]
	default:
		return conn
	}

	// The userinfo ends at the "@" before the host. A "/", "?" or "#" in the
	// password comes before that "@", so look for an "@" after the first of
	// them; otherwise the userinfo ends at the last "@" before the path.
	var at int
	if sep := strings.IndexAny(rest, "/?#"); sep >= 0 {
		if i := strings.IndexByte(rest[sep:], '@'); i >= 0 {
			at = sep + i
		} else {
			at = strings.LastIndexByte(rest[:sep], '@')
		}
	} else {
		at = strings.LastIndexByte(rest, '@')
	}
	if at < 0 {
		return conn
	}

	userinfo := rest[:at]
	colon := strings.IndexByte(userinfo, ':')
	if colon < 0 {
		return conn
	}

	fixed := conn[:len(conn)-len(rest)] + userinfo[:colon+1] + escapeUserinfo(userinfo[colon+1:]) + rest[at:]
	if _, err := pq.NewConnector(fixed); err != nil {
		return conn
	}
	return fixed
}

// escapeUserinfo percent-encodes the bytes of s that are not allowed in the
// userinfo part of a URL, keeping valid percent sequences as they are.
func escapeUserinfo(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			b.WriteString(s[i : i+3])
			i += 2
		case isUserinfoByte(c):
			b.WriteByte(c)
		default:
			const hex = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}

// isUserinfoByte reports whether c can appear unescaped in URL userinfo:
// unreserved characters, sub-delimiters and ":".
func isUserinfoByte(c byte) bool {
	if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' {
		return true
	}
	return strings.IndexByte("-._~!$&'()*+,;=:", c) >= 0
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}
