package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const etc = "etc/systemd/system"

var paths = []string{etc, "run/systemd/system", "usr/local/lib/systemd/system", "usr/lib/systemd/system"}
var targets = []string{"multi-user.target", "timers.target"}
var masked = errors.New("masked")
var envName = regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]*$")

const servicePath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

type Config struct {
	name, path, description, kind, restart, dir, target  string
	optional, remain, persistent, wake                   bool
	start, stop                                          [][]string
	env, cal, wanted                                     []string
	delay, startTimeout, stopTimeout, interval, accuracy time.Duration
	burst                                                int
}

func valid(name string) bool {
	return !strings.ContainsRune(name, 0) && validUnit(name, 1) && (strings.HasSuffix(name, ".service") || strings.HasSuffix(name, ".timer"))
}
func timer(n string) bool { return strings.HasSuffix(n, ".timer") }
func load(fs *os.Root, n string, hostWake bool) (*Config, error) {
	if !valid(n) {
		return nil, fmt.Errorf("unsupported unit %q", n)
	}
	c := &Config{name: n, kind: "simple", restart: "no", dir: "/", target: strings.TrimSuffix(n, ".timer") + ".service", delay: 100 * time.Millisecond, interval: 10 * time.Second, burst: 5, startTimeout: -1, stopTimeout: 90 * time.Second, accuracy: time.Minute}
	drops := []string{n + ".d", filepath.Ext(n)[1:] + ".d"}
	ext := filepath.Ext(n)
	for i, ch := range strings.TrimSuffix(n, ext) {
		if ch == '-' {
			drops = append(drops, n[:i+1]+ext+".d")
		}
	}
	for _, dir := range paths {
		sub, e := fs.OpenRoot(dir)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		for _, drop := range drops {
			if _, e := sub.Lstat(drop); e == nil {
				sub.Close()
				return nil, fmt.Errorf("%s: unsupported drop-in %s", n, drop)
			} else if !os.IsNotExist(e) {
				sub.Close()
				return nil, e
			}
		}
		if c.path != "" {
			sub.Close()
			continue
		}
		p := dir + "/" + n
		st, e := sub.Lstat(n)
		if os.IsNotExist(e) {
			sub.Close()
			continue
		}
		if e != nil {
			sub.Close()
			return nil, e
		}
		link, _ := sub.Readlink(n)
		sub.Close()
		if link == "/dev/null" || st.Size() == 0 {
			return nil, masked
		}
		if !st.Mode().IsRegular() {
			return nil, fmt.Errorf("%s: unsafe fragment", p)
		}
		c.path = p
	}
	if c.path == "" {
		return nil, os.ErrNotExist
	}
	f, e := fs.Open(c.path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1024*1024)
	section, prefix := "", ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		line = prefix + line
		prefix = ""
		if (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1 {
			prefix = strings.TrimSuffix(line, "\\") + " "
			continue
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			if section == "Unit" || section == "Install" || section == "Service" && !timer(n) || section == "Timer" && timer(n) {
				continue
			}
			return nil, fmt.Errorf("%s: unsupported %s", n, line)
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || strings.ContainsRune(line, 0) {
			return nil, fmt.Errorf("%s: malformed %s", n, key)
		}
		if e := c.assign(section+"."+key, value); e != nil {
			return nil, fmt.Errorf("%s: %s: %w", n, key, e)
		}
	}
	if e := scanner.Err(); e != nil {
		return nil, e
	}
	if prefix != "" {
		return nil, fmt.Errorf("%s: incomplete line", n)
	}
	if timer(n) {
		if c.wake && !hostWake {
			return nil, fmt.Errorf("%s: WakeSystem requires host wake capability", n)
		}
		if len(c.cal) == 0 {
			return nil, fmt.Errorf("%s: no valid OnCalendar", n)
		}
		return c, nil
	}
	if len(c.start) == 0 || c.kind == "simple" && len(c.start) > 1 {
		return nil, fmt.Errorf("%s: invalid ExecStart count", n)
	}
	if c.kind == "oneshot" && c.restart == "always" {
		return nil, fmt.Errorf("%s: oneshot Restart=always", n)
	}
	if c.startTimeout < 0 {
		c.startTimeout = 0
		if c.kind == "simple" {
			c.startTimeout = 90 * time.Second
		}
	}
	return c, nil
}
func (c *Config) assign(key, v string) error {
	bad := errors.New("unsupported directive or value")
	if strings.Contains(strings.ReplaceAll(v, "%%", ""), "%") {
		return errors.New("unsupported specifier")
	}
	v = strings.ReplaceAll(v, "%%", "%")
	switch key {
	case "Unit.Description":
		c.description = v
	case "Unit.Documentation":
	case "Unit.StartLimitBurst":
		n, e := strconv.ParseUint(v, 10, 32)
		if e != nil {
			return e
		}
		c.burst = int(n)
	case "Unit.StartLimitIntervalSec", "Service.RestartSec", "Service.TimeoutSec", "Service.TimeoutStartSec", "Service.TimeoutStopSec", "Timer.AccuracySec", "Timer.RandomizedDelaySec":
		d, e := duration(v)
		if e != nil {
			return e
		}
		switch key {
		case "Unit.StartLimitIntervalSec":
			c.interval = d
		case "Service.RestartSec":
			c.delay = d
		case "Service.TimeoutSec":
			c.startTimeout = d
			c.stopTimeout = d
		case "Service.TimeoutStartSec":
			c.startTimeout = d
		case "Service.TimeoutStopSec":
			c.stopTimeout = d
		case "Timer.AccuracySec":
			c.accuracy = d
		case "Timer.RandomizedDelaySec":
			if d != 0 {
				return bad
			}
		}
	case "Service.RemainAfterExit", "Timer.Persistent", "Timer.WakeSystem":
		b := boolean(v)
		if b < 0 {
			return bad
		}
		switch key {
		case "Service.RemainAfterExit":
			c.remain = b != 0
		case "Timer.Persistent":
			c.persistent = b != 0
		case "Timer.WakeSystem":
			c.wake = b != 0
		}
	case "Service.Type":
		if v != "simple" && v != "oneshot" {
			return bad
		}
		c.kind = v
	case "Service.Restart":
		if v != "no" && v != "always" && v != "on-failure" {
			return bad
		}
		c.restart = v
	case "Service.WorkingDirectory":
		c.optional = strings.HasPrefix(v, "-")
		c.dir = strings.TrimPrefix(v, "-")
		if c.dir == "~" {
			c.dir = os.Getenv("HOME")
		}
		if !filepath.IsAbs(c.dir) {
			return bad
		}
	case "Service.Environment":
		if v == "" {
			c.env = nil
			return nil
		}
		a, e := words(v)
		if e != nil {
			return e
		}
		for _, s := range a {
			k, _, ok := strings.Cut(s, "=")
			if !ok || !envName.MatchString(k) {
				return bad
			}
			c.env = append(c.env, s)
		}
	case "Service.ExecStart", "Service.ExecStop":
		list := &c.start
		if key == "Service.ExecStop" {
			list = &c.stop
		}
		if v == "" {
			*list = nil
			return nil
		}
		a, e := words(v)
		if e != nil {
			return e
		}
		if len(a) == 0 || a[0] == "" || strings.ContainsRune("-@:+!|", rune(a[0][0])) || strings.HasSuffix(a[0], "/") || strings.Contains(a[0], "$") || strings.Contains(a[0], "/") && !filepath.IsAbs(a[0]) {
			return bad
		}
		for _, s := range a {
			if s == ";" {
				return bad
			}
		}
		switch filepath.Base(a[0]) {
		case "init", "systemd", "shutdown", "halt", "reboot", "poweroff", "mount", "umount", "systemctl", "telinit", "kexec", "swapon", "swapoff":
			return bad
		}
		*list = append(*list, a)
	case "Timer.OnCalendar":
		if v == "" {
			c.cal = nil
			return nil
		}
		if _, _, e := calendar(v, -1); e != nil {
			fmt.Fprintf(os.Stderr, "%s: invalid OnCalendar: %v\n", c.name, e)
			return nil
		}
		c.cal = append(c.cal, v)
	case "Timer.Unit":
		if !valid(v) || timer(v) {
			return bad
		}
		c.target = v
	case "Install.WantedBy":
		if v == "" {
			c.wanted = nil
		}
		for _, name := range strings.Fields(v) {
			if name != targets[0] && name != targets[1] {
				return bad
			}
			c.wanted = append(c.wanted, name)
		}
	default:
		return bad
	}
	return nil
}
