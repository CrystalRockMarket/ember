package broker

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestReadProfileHardening pins the S2 fix: the read profile has no
// DAC-read capability and no usable IP egress.
func TestReadProfileHardening(t *testing.T) {
	got := strings.Join(SandboxArgs(profRead, []string{"/root", "/home", "/etc/ssh"}, false, time.Minute), " ")
	for _, want := range []string{
		"InaccessiblePaths=-/root",
		"InaccessiblePaths=-/home",
		"InaccessiblePaths=-/etc/ssh",
		"CapabilityBoundingSet=",
		"RestrictAddressFamilies=AF_UNIX AF_NETLINK AF_INET AF_INET6",
		"IPAddressDeny=any",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("read profile is missing %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "CAP_DAC_READ_SEARCH") {
		t.Errorf("read profile still grants CAP_DAC_READ_SEARCH\n%s", got)
	}
}

// TestAgentUnitHidesSensitivePaths keeps the packaged unit in step with the
// broker's built-in hidden list.
func TestAgentUnitHidesSensitivePaths(t *testing.T) {
	b, err := os.ReadFile("../../packaging/systemd/ember-agent.service")
	if err != nil {
		t.Fatal(err)
	}
	unit := string(b)
	for _, want := range []string{"/root", "/home", "/etc/ssh", "/etc/sudoers", "/etc/sudoers.d", "/var/lib/ember/*/keys"} {
		if !strings.Contains(unit, "-"+want) {
			t.Errorf("agent unit does not hide %s", want)
		}
	}
}
