package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestC01Upstream(t *testing.T) {
	file := os.Getenv("CALENDAR_SOURCE")
	if file == "" {
		file = "../../.specify/workflows/runs/c40b4f09/upstream/test-calendarspec.c"
	}
	data, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != "c3cd947bded4fe9f5a4285d9001a32e039d651a0a8f85f1887193823241bf907" {
		t.Fatal("incorrect systemd v262.2 source")
	}
	re := regexp.MustCompile("(?m)^ +(?:test_one|test_next|assert_se\\(calendar_spec_from_string)\\(\"(.*?)\", (.*)\\);$")
	rows := re.FindAllStringSubmatch(string(data), -1)
	if len(rows) != 129 {
		t.Fatalf("extracted %d vectors", len(rows))
	}
	zone, child := os.LookupEnv("TEST_ZONE")
	zones := map[string]bool{}
	for _, row := range rows {
		input, err := strconv.Unquote("\"" + row[1] + "\"")
		if err != nil {
			t.Fatal(row, err)
		}
		arg := row[2]
		if strings.Contains(row[0], "test_next") {
			p := strings.Split(arg, ", ")
			tz := strings.Trim(p[0], "\"")
			if !child {
				zones[tz] = true
				continue
			}
			if zone != tz {
				continue
			}
			base, _ := strconv.ParseInt(p[1], 10, 64)
			want, _ := strconv.ParseInt(p[2], 10, 64)
			_, next, err := calendar(input, base)
			if err != nil || next != want {
				t.Errorf("%s got %d %v", row[0], next, err)
			}
			continue
		}
		if child {
			continue
		}
		norm, _, err := calendar(input, -1)
		if strings.HasPrefix(arg, "&c") {
			want := syscall.EINVAL
			if strings.HasSuffix(arg, "ERANGE") {
				want = syscall.ERANGE
			}
			if err != want {
				t.Errorf("%s got %v", row[0], err)
			}
		} else if norm != strings.Trim(arg, "\"") || err != nil {
			t.Errorf("%s got %q %v", row[0], norm, err)
		} else if again, _, err := calendar(norm, -1); err != nil || again != norm {
			t.Errorf("%s normalized %q reparsed as %q: %v", row[0], norm, again, err)
		}
	}
	for tz := range zones {
		cmd := exec.Command(os.Args[0], "-test.run=^TestC01Upstream$")
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "TZ=") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "TEST_ZONE="+tz)
		if tz != "NULL" {
			cmd.Env = append(cmd.Env, "TZ="+tz)
		}
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Errorf("%s %s %v", tz, out, e)
		}
	}
}
func TestNative(t *testing.T) {
	n := time.Now().UnixMicro()
	for range 2 {
		_, u, e := calendar("hourly", n)
		if e != nil || u <= n || u > n+3600_000000 {
			t.Fatal(n, u, e)
		}
		n = u
	}
	if d, e := duration("1min 2s 3us"); e != nil || d != 62*time.Second+3*time.Microsecond {
		t.Fatal(d, e)
	}
	a, e := words("echo 'one two' \"\" x\\sy $A " + "$" + "{A} $$")
	if e != nil {
		t.Fatal(e)
	}
	got, e := expand(a, []string{"A=b c"})
	if e != nil || strings.Join(got, "|") != "echo|one two||x y|b|c|b c|$" {
		t.Fatal(got, e)
	}
}
func TestKernelUID(t *testing.T) {
	uid, err := kernelUID()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "Uid:"); ok {
			want, err := strconv.ParseUint(strings.Fields(rest)[0], 10, 32)
			if err != nil || uint32(want) != uid {
				t.Fatalf("kernelUID=%d status=%q err=%v", uid, line, err)
			}
			return
		}
	}
	t.Fatal("missing Uid in /proc/self/status")
}
