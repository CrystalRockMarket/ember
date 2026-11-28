package policy

import (
	"regexp"
	"strings"
)

// ClassifyCommand sorts a shell command into read / change / destructive /
// forbidden. When in doubt it chooses the more dangerous class. "read"
// commands additionally run inside a kernel-enforced read-only sandbox, so
// a misclassification there still cannot write to the system.

type rule struct {
	re  *regexp.Regexp
	why string
}

func rules(pairs ...string) []rule {
	out := make([]rule, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, rule{regexp.MustCompile(pairs[i]), pairs[i+1]})
	}
	return out
}

// Never allowed, at any power level, with or without approval.
var forbidden = rules(
	`(^|[;&|]\s*)(sudo\s+)?rm\s+(-\S*\s+)*(-\S*r\S*f|-\S*f\S*r|--recursive\s+--force|--force\s+--recursive)\S*\s+(--no-preserve-root\s+)?/(\*|\s|$)`, "recursive delete of /",
	`--no-preserve-root`, "--no-preserve-root",
	`\bmkfs(\.\w+)?\b`, "formatting a filesystem",
	`\bdd\b.*\bof=/dev/(sd|nvme|vd|xvd|hd|mmcblk|md|dm-|mapper)`, "writing raw to a disk",
	`>\s*/dev/(sd|nvme|vd|xvd|hd|mmcblk)`, "redirecting into a disk device",
	`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}`, "fork bomb",
	`\b(wipefs|blkdiscard)\b`, "wiping a block device",
	`/etc/ember\b`, "modifying Ember's own configuration",
	`/usr/bin/ember\b`, "modifying Ember itself",
	`\bsystemctl\b.*\b(stop|disable|mask|kill|edit|set-property|revert)\b.*\bember`, "disabling Ember",
	`\bember-(agent|broker)\b.*\b(kill|pkill)\b|\b(kill|pkill|killall)\b.*\bember`, "killing Ember",
	`\b(systemd-run|nsenter|unshare|chroot|machinectl|busctl|dbus-send|gdbus)\b`, "escaping Ember's sandbox",
	`\bchmod\s+(-\S+\s+)*[0-7]*777\s+/(\s|$)`, "chmod 777 on /",
	`\b(passwd|usermod\s+-p|chpasswd)\b.*\broot\b`, "changing the root password",
	`\buserdel\b.*\broot\b`, "deleting root",
	`\bcrontab\s+-[er]\b|\bat\s+(now|[0-9])`, "scheduling code outside Ember's sandbox",
	`\bauditctl\s+-D`, "tampering with the audit trail",
	`/etc/ssh/ssh_host_`, "touching SSH host keys",
)

// Read-only access is fine here, but any command that could change these
// places is refused: they would let code run outside Ember's sandbox, or
// erase its record.
var protectedWrite = rules(
	`/etc/sudoers`, "editing sudoers",
	`/etc/cron|/var/spool/cron`, "scheduling code outside Ember's sandbox",
	`/etc/systemd/system/|/lib/systemd/system|/usr/lib/systemd/system`, "installing system units outside Ember's sandbox",
	`/root/\.ssh|/\.ssh/authorized_keys`, "changing SSH access",
	`/var/log/ember`, "tampering with the audit trail",
)

// Allowed only at power=full, or with a human's approval.
var destructive = rules(
	`\brm\s+(-\S*\s+)*-\S*[rR]`, "recursive delete",
	`\brm\s+.*\*`, "wildcard delete",
	`\bdd\b`, "dd",
	`\b(shred|truncate)\b`, "destroying file contents",
	`\b(chmod|chown|chgrp)\s+(-\S+\s+)*-\S*R`, "recursive permission change",
	`\b(userdel|deluser|groupdel|delgroup)\b`, "deleting users or groups",
	`\b(iptables|ip6tables)\s+.*-(F|X|P)\b|\bnft\s+flush\b`, "flushing the firewall",
	`\bufw\s+(disable|reset)\b`, "turning the firewall off",
	`\b(reboot|shutdown|poweroff|halt)\b|\binit\s+[06]\b|systemctl\s+(reboot|poweroff|halt)`, "rebooting or powering off",
	`\bapt(-get)?\s+.*\b(purge|remove|autoremove)\b|\bdpkg\s+(-r|-P|--remove|--purge)\b`, "removing packages",
	`\b(docker|podman)\s+(.*\s)?(rm|rmi|prune|volume\s+rm|system\s+prune)\b`, "deleting containers or volumes",
	`\b(parted|fdisk|sfdisk|gdisk|lvremove|vgremove|pvremove|zpool\s+destroy|zfs\s+destroy)\b`, "editing disks or volumes",
	`\b(curl|wget)\b.*\|\s*(sudo\s+)?(ba|z|da)?sh\b`, "piping a download into a shell",
	`\bgit\s+(reset\s+--hard|clean\s+-\S*f)`, "discarding git changes",
	`\bmv\s+.*\s/(etc|usr|bin|sbin|lib|boot)(/|\s|$)`, "moving system files",
	`>\s*/etc/`, "overwriting a file in /etc",
	`\bkill\s+-9\b|\bkillall\b|\bpkill\b`, "force-killing processes",
)

// Commands that only read. Each entry: command name -> optional check on args.
var readOnly = map[string]func(args []string) bool{
	"ls": nil, "cat": nil, "head": nil, "tail": noFollowForever, "less": nil, "more": nil, "wc": nil, "stat": nil, "file": nil,
	"grep": nil, "egrep": nil, "fgrep": nil, "rg": nil, "zgrep": nil, "zcat": nil, "awk": noAwkSystem, "sort": noOutput, "uniq": nil, "cut": nil,
	"tr": nil, "column": nil, "diff": nil, "cmp": nil, "md5sum": nil, "sha256sum": nil, "sha1sum": nil, "basename": nil, "dirname": nil,
	"readlink": nil, "realpath": nil, "which": nil, "whereis": nil, "type": nil, "echo": nil, "printf": nil, "true": nil, "date": nil,
	"uname": nil, "hostname": noArgs, "hostnamectl": statusOnly, "uptime": nil, "whoami": nil, "id": nil, "groups": nil, "who": nil, "w": nil,
	"last": nil, "lastlog": nil, "free": nil, "vmstat": nil, "iostat": nil, "mpstat": nil, "sar": nil, "top": batchTop, "ps": nil, "pstree": nil,
	"pgrep": nil, "pidof": nil, "lsof": nil, "df": nil, "du": nil, "lsblk": nil, "blkid": nil, "findmnt": nil, "mount": noArgs,
	"lscpu": nil, "lsmem": nil, "lspci": nil, "lsusb": nil, "lsmod": nil, "dmidecode": nil, "sensors": nil, "nproc": nil, "getconf": nil,
	"env": noArgs, "printenv": nil, "locale": nil, "timedatectl": statusOnly, "localectl": statusOnly, "loginctl": listOnly,
	"ss": nil, "netstat": nil, "ip": ipShow, "ping": limitedPing, "dig": nil, "host": nil, "nslookup": nil, "resolvectl": statusOnly,
	"traceroute": nil, "tracepath": nil, "nmcli": listOnly, "curl": curlRead, "getent": nil,
	"systemctl": systemctlRead, "journalctl": journalRead, "systemd-analyze": nil, "systemd-cgls": nil, "systemd-cgtop": nil,
	"dmesg": noClear, "apt": aptRead, "apt-cache": nil, "apt-get": aptGetRead, "apt-mark": aptMarkRead, "dpkg": dpkgRead, "dpkg-query": nil,
	"snap": snapRead, "ufw": ufwRead, "iptables": iptRead, "ip6tables": iptRead, "nft": nftRead, "fail2ban-client": statusOnly,
	"docker": dockerRead, "podman": dockerRead, "find": findRead, "tree": nil, "lslocks": nil, "ipcs": nil,
	"needrestart": needrestartRead, "ubuntu-advantage": statusOnly, "pro": statusOnly, "nginx": nginxTest, "apachectl": apacheTest,
	"sshd": sshdTest, "openssl": nil, "certbot": certbotRead, "crontab": crontabList, "man": nil, "whatis": nil, "apropos": nil,
	"zpool": zRead, "zfs": zRead, "lvs": nil, "vgs": nil, "pvs": nil, "smartctl": smartRead, "mdadm": mdRead,
	"test": nil, "[": nil, "sleep": nil, "xargs": nil, "jq": nil, "yq": nil, "base64": nil, "strings": nil, "hexdump": nil, "od": nil,
}

var splitRe = regexp.MustCompile(`\|\||&&|[;|\n]`)
var redirRe = regexp.MustCompile(`(^|[^0-9&<>])>>?\s*([^\s&>;|)]+)|\d>>?\s*([^\s&>;|)]+)|&>\s*([^\s;|)]+)`)

func ClassifyCommand(cmd string) (Risk, string) {
	risk, why := classify(cmd)
	if risk != RiskRead && risk != RiskForbidden {
		for _, r := range protectedWrite {
			if r.re.MatchString(cmd) {
				return RiskForbidden, r.why
			}
		}
	}
	return risk, why
}

func classify(cmd string) (Risk, string) {
	c := strings.TrimSpace(cmd)
	if c == "" {
		return RiskForbidden, "empty command"
	}
	for _, r := range forbidden {
		if r.re.MatchString(c) {
			return RiskForbidden, r.why
		}
	}
	for _, r := range destructive {
		if r.re.MatchString(c) {
			return RiskDestructive, r.why
		}
	}
	if strings.Contains(c, "$(") || strings.Contains(c, "`") || strings.Contains(c, "<(") {
		return RiskChange, "uses command substitution (cannot be verified read-only)"
	}
	for _, m := range redirRe.FindAllStringSubmatch(c, -1) {
		target := m[2] + m[3] + m[4]
		if target != "/dev/null" && target != "&1" && target != "&2" && !strings.HasPrefix(target, "&") {
			return RiskChange, "writes output to " + target
		}
	}
	for _, seg := range splitRe.Split(c, -1) {
		f := strings.Fields(strings.TrimSpace(seg))
		for len(f) > 0 && (strings.Contains(f[0], "=") && !strings.HasPrefix(f[0], "=")) { // VAR=x cmd
			f = f[1:]
		}
		if len(f) == 0 {
			continue
		}
		if f[0] == "sudo" {
			f = f[1:]
			for len(f) > 0 && strings.HasPrefix(f[0], "-") {
				f = f[1:]
			}
			if len(f) == 0 {
				continue
			}
		}
		if f[0] == "timeout" && len(f) > 2 {
			f = f[2:]
		}
		name := f[0]
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		check, ok := readOnly[name]
		if !ok {
			return RiskChange, name + " may change the system"
		}
		if check != nil && !check(f[1:]) {
			return RiskChange, name + " with these arguments may change the system"
		}
		if name == "xargs" && len(f) > 1 {
			sub := f[1:]
			for len(sub) > 0 && strings.HasPrefix(sub[0], "-") {
				sub = sub[1:]
			}
			if len(sub) > 0 {
				if _, ok := readOnly[sub[0]]; !ok {
					return RiskChange, "xargs runs " + sub[0]
				}
			}
		}
	}
	return RiskRead, "read-only command"
}

func first(a []string) string {
	for _, s := range a {
		if !strings.HasPrefix(s, "-") {
			return s
		}
	}
	return ""
}
func has(a []string, opts ...string) bool {
	for _, s := range a {
		for _, o := range opts {
			if s == o || strings.HasPrefix(s, o+"=") {
				return true
			}
		}
	}
	return false
}
func in(s string, set ...string) bool {
	for _, x := range set {
		if s == x {
			return true
		}
	}
	return false
}

func noArgs(a []string) bool          { return len(a) == 0 }
func noOutput(a []string) bool        { return !has(a, "-o", "--output") }
func noFollowForever(a []string) bool { return !has(a, "-f", "-F", "--follow") }
func noClear(a []string) bool {
	return !has(a, "-c", "-C", "--clear", "--read-clear", "-n", "--console-level")
}
func noAwkSystem(a []string) bool {
	j := strings.Join(a, " ")
	return !strings.Contains(j, "system(") && !strings.Contains(j, "> ") && !strings.Contains(j, "|")
}
func batchTop(a []string) bool { return has(a, "-b") && has(a, "-n") }
func statusOnly(a []string) bool {
	f := first(a)
	return f == "" || in(f, "status", "show", "list", "-t", "query", "--version", "version")
}
func listOnly(a []string) bool {
	f := first(a)
	return f == "" || strings.HasPrefix(f, "list") || in(f, "show", "status", "show-session", "show-user", "device", "connection", "general") && !has(a, "delete", "down", "up", "modify")
}
func limitedPing(a []string) bool { return has(a, "-c") }
func ipShow(a []string) bool {
	for _, s := range a {
		if in(s, "add", "del", "delete", "change", "replace", "set", "flush", "append") {
			return false
		}
	}
	return true
}
func curlRead(a []string) bool {
	return !has(a, "-o", "-O", "--output", "--remote-name", "-T", "--upload-file", "-X", "--request", "-d", "--data", "-F", "--form", "--unix-socket", "--abstract-unix-socket", "-K", "--config")
}
func systemctlRead(a []string) bool {
	return in(first(a), "", "status", "show", "list-units", "list-unit-files", "list-timers", "list-sockets", "list-dependencies",
		"is-active", "is-enabled", "is-failed", "is-system-running", "cat", "get-default", "--failed", "help")
}
func journalRead(a []string) bool {
	return !has(a, "--vacuum-size", "--vacuum-time", "--vacuum-files", "--rotate", "--flush", "--relinquish-var", "--setup-keys", "-f", "--follow")
}
func aptRead(a []string) bool {
	return in(first(a), "list", "show", "policy", "search", "depends", "rdepends", "changelog") || has(a, "-s", "--simulate", "--dry-run")
}
func aptGetRead(a []string) bool {
	return has(a, "-s", "--simulate", "--dry-run", "--just-print") || in(first(a), "check", "changelog")
}
func aptMarkRead(a []string) bool {
	return in(first(a), "showhold", "showauto", "showmanual", "showinstall")
}
func dpkgRead(a []string) bool {
	return has(a, "-l", "-L", "-S", "-s", "-p", "--list", "--listfiles", "--search", "--status", "--get-selections", "--audit", "-C", "--print-architecture", "--verify", "-V")
}
func snapRead(a []string) bool {
	return in(first(a), "list", "info", "changes", "services", "version", "connections", "find")
}
func ufwRead(a []string) bool { return in(first(a), "status", "show", "app") && !has(a, "update") }
func iptRead(a []string) bool {
	return has(a, "-L", "-S", "--list", "--list-rules", "-nvL", "-nL", "-vL")
}
func nftRead(a []string) bool         { return first(a) == "list" }
func needrestartRead(a []string) bool { return has(a, "-b") }
func nginxTest(a []string) bool       { return has(a, "-t", "-T", "-v", "-V") }
func apacheTest(a []string) bool {
	return in(first(a), "-t", "-S", "-M", "-v", "configtest") || has(a, "-t", "-S", "-M", "-v")
}
func sshdTest(a []string) bool    { return has(a, "-t", "-T") }
func certbotRead(a []string) bool { return in(first(a), "certificates", "plugins", "--version") }
func crontabList(a []string) bool { return has(a, "-l") }
func zRead(a []string) bool       { return in(first(a), "list", "status", "get", "iostat", "history") }
func smartRead(a []string) bool {
	return has(a, "-a", "-H", "-i", "-A", "--all", "--health", "--info", "-x") && !has(a, "-t", "--test", "-s", "-o", "-S")
}
func mdRead(a []string) bool { return has(a, "--detail", "-D", "--examine", "-E", "--query", "-Q") }
func findRead(a []string) bool {
	return !has(a, "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls")
}
func dockerRead(a []string) bool {
	f := first(a)
	if in(f, "ps", "images", "inspect", "logs", "info", "version", "top", "port", "diff", "history", "events") {
		return !has(a, "-f", "--follow") || f != "logs"
	}
	if f == "stats" {
		return has(a, "--no-stream")
	}
	if in(f, "container", "image", "volume", "network", "system", "compose") {
		rest := a[1:]
		g := first(rest)
		return in(g, "ls", "list", "inspect", "ps", "df", "info", "logs", "config", "images") && !has(rest, "-f", "--follow")
	}
	return false
}
