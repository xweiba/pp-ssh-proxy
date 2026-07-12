package logger

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"ssh-proxy/internal/config"
)

var (
	initOnce sync.Once
	initErr  error
	appLog   *log.Logger
	subLog   *log.Logger
	proxyLog *log.Logger
	files    []*os.File
)

// Init creates persistent log files under the app data directory logs subdirectory.
func Init() error {
	initOnce.Do(func() {
		dir, err := Dir()
		if err != nil {
			initErr = err
			return
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			initErr = fmt.Errorf("create log dir: %w", err)
			return
		}

		appLog = newFileLogger(filepath.Join(dir, "app.log"), "APP")
		subLog = newFileLogger(filepath.Join(dir, "subscription.log"), "SUB")
		proxyLog = newFileLogger(filepath.Join(dir, "proxy.log"), "PROXY")
		log.Printf("Logs: %s", dir)
	})
	return initErr
}

func newFileLogger(path, prefix string) *log.Logger {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Printf("[logger] open %s: %v", path, err)
		return log.New(io.Discard, "", 0)
	}
	files = append(files, f)
	return log.New(io.MultiWriter(f, os.Stderr), "["+prefix+"] ", log.LstdFlags|log.Lmicroseconds|log.Lshortfile)
}

func Dir() (string, error) {
	return config.FilePath("logs")
}

func Path(name string) string {
	dir, err := Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

func App() *log.Logger {
	_ = Init()
	if appLog == nil {
		return log.Default()
	}
	return appLog
}

func Subscription() *log.Logger {
	_ = Init()
	if subLog == nil {
		return log.Default()
	}
	return subLog
}

func Proxy() *log.Logger {
	_ = Init()
	if proxyLog == nil {
		return log.Default()
	}
	return proxyLog
}

var uuidLike = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// Redact hides secrets while preserving enough information for debugging.
func Redact(s string) string {
	if s == "" {
		return s
	}
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		if u.User != nil {
			u.User = url.User("***")
		}
		if u.RawQuery != "" {
			u.RawQuery = "redacted=1"
		}
		return u.String()
	}
	s = uuidLike.ReplaceAllString(s, "***uuid***")
	for _, key := range []string{"password", "passwd", "token", "secret", "key", "uuid"} {
		re := regexp.MustCompile(`(?i)(` + key + `\s*[:=]\s*)[^\s,;]+`)
		s = re.ReplaceAllString(s, `${1}***`)
	}
	return s
}

func ShortHash(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", sum[:4])
}

func SafeNodeName(name string) string {
	name = strings.TrimSpace(name)
	if len([]rune(name)) <= 120 {
		return name
	}
	r := []rune(name)
	return string(r[:120]) + "…"
}
