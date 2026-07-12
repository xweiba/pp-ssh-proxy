package api

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ssh-proxy/internal/logger"

	"github.com/gin-gonic/gin"
)

var allowedLogFiles = map[string]string{
	"app":              "app.log",
	"app.log":          "app.log",
	"subscription":     "subscription.log",
	"subscription.log": "subscription.log",
	"proxy":            "proxy.log",
	"proxy.log":        "proxy.log",
	"dev-server":       "dev-server.log",
	"dev-server.log":   "dev-server.log",
}

func HandleListLogs(c *gin.Context) {
	dir, err := logger.Dir()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	entries, _ := os.ReadDir(dir)
	type item struct {
		Name      string `json:"name"`
		Size      int64  `json:"size"`
		UpdatedAt string `json:"updatedAt"`
	}
	out := []item{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, _ := e.Info()
		updated := ""
		size := int64(0)
		if info != nil {
			updated = info.ModTime().Format("2006-01-02 15:04:05")
			size = info.Size()
		}
		out = append(out, item{Name: e.Name(), Size: size, UpdatedAt: updated})
	}
	c.JSON(http.StatusOK, out)
}

func HandleGetLog(c *gin.Context) {
	name := c.Param("name")
	file, ok := allowedLogFiles[name]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid log name"})
		return
	}
	tail := 300
	if v := c.Query("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 5000 {
			tail = n
		}
	}
	dir, err := logger.Dir()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	path := filepath.Join(dir, file)
	lines, err := tailLines(path, tail)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusOK, gin.H{"name": file, "lines": []string{}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"name": file, "lines": lines})
}

func tailLines(path string, max int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]string, 0, max)
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := logger.Redact(s.Text())
		if len(buf) >= max {
			copy(buf, buf[1:])
			buf[len(buf)-1] = line
		} else {
			buf = append(buf, line)
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return buf, nil
}
