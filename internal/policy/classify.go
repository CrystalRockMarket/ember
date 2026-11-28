package policy

import (
	"fmt"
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
	"grep": nil, "egrep": nil, "fgrep": nil, "rg": nil, "zgrep": nil, "zcat": nil, "awk": noAwkSystem, "uniq": nil, "cut": nil,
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
	"sshd": sshdTest, "openssl": nil, "certbot": certbotRead, "crontab": crontabList, "whatis": nil, "apropos": nil,
	"zpool": zRead, "zfs": zRead, "lvs": nil, "vgs": nil, "pvs": nil, "smartctl": smartRead, "mdadm": mdRead,
	"test": nil, "[": nil, "sleep": nil, "jq": nil, "yq": nil, "base64": nil, "strings": nil, "hexdump": nil, "od": nil,
}

// redirRe finds output redirections. Only /dev/null and file-descriptor
// duplication (>&1, >&2) are harmless enough to keep a command read-only.
var redirRe = regexp.MustCompile(`(^|[^0-9&<>])>>?\s*([^\s&>;|)]+)|\d>>?\s*([^\s&>;|)]+)|&>\s*([^\s;|)]+)`)

// inputRedirRe finds input redirections, including heredocs. Reading from a
// path is not a write, but it is not a command from the allowlist either, so
// it must not inherit the read-only profile without review.
var inputRedirRe = regexp.MustCompile(`(^|[^0-9&<>])<<?-?\s*([^\s&<>;|)]*)|\d<<?-?\s*([^\s&<>;|)]*)`)

// trustedBinDirs are the only directories an allowlisted command may be
// invoked from by absolute path. Without this, a writable directory (for
// example /var/lib/ember, which the agent owns) could supply a malicious
// binary named "cat" and the read profile would execute it as root.
var trustedBinDirs = []string{"/bin", "/usr/bin", "/sbin", "/usr/sbin", "/usr/local/bin", "/usr/local/sbin"}

func trustedBinDir(d string) bool { return in(d, trustedBinDirs...) }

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

// splitSegments breaks a shell command at operators that start a new
// command: ;, &&, ||, |, a bare & and newline. It is quote-aware, so
// separators inside single or double quotes stay literal. Everything that
// can change how a segment is parsed — command substitution, parameter
// expansion, subshells, brace expansion and unterminated quoting — is an
// error. The caller turns that error into a hard deny (fail closed).
func splitSegments(c string) ([]string, error) {
	var segs []string
	var b strings.Builder
	const (
		unquoted = iota
		singleQuoted
		doubleQuoted
	)
	state := unquoted
	escaped := false
	trailingSep := ""
	background := false

	emit := func(sep string) {
		segs = append(segs, b.String())
		b.Reset()
		trailingSep = sep
	}
	for i := 0; i < len(c); i++ {
		ch := c[i]
		if escaped {
			b.WriteByte(ch)
			escaped = false
			continue
		}
		if state == singleQuoted {
			b.WriteByte(ch)
			if ch == '\'' {
				state = unquoted
			}
			continue
		}
		if state == doubleQuoted {
			switch ch {
			case '\\':
				escaped = true
				b.WriteByte(ch)
			case '"':
				state = unquoted
				b.WriteByte(ch)
			case '`':
				return nil, fmt.Errorf("backtick command substitution")
			case '$':
				if i+1 < len(c) && (c[i+1] == '(' || c[i+1] == '{') {
					return nil, fmt.Errorf("command or parameter substitution")
				}
				b.WriteByte(ch)
			default:
				b.WriteByte(ch)
			}
			continue
		}

		// unquoted
		switch ch {
		case '\\':
			escaped = true
			b.WriteByte(ch)
		case '\'':
			state = singleQuoted
			b.WriteByte(ch)
		case '"':
			state = doubleQuoted
			b.WriteByte(ch)
		case '`':
			return nil, fmt.Errorf("backtick command substitution")
		case '$':
			if i+1 < len(c) && (c[i+1] == '(' || c[i+1] == '{' || c[i+1] == '[') {
				return nil, fmt.Errorf("command, parameter or arithmetic substitution")
			}
			b.WriteByte(ch)
		case '(', ')', '{', '}':
			return nil, fmt.Errorf("unquoted shell metacharacter %q", string(ch))
		case '\n', ';':
			emit(string(ch))
		case '&':
			switch {
			case i+1 < len(c) && c[i+1] == '&':
				emit("&&")
				i++
			case i+1 < len(c) && c[i+1] == '>':
				// &> and &>> are output redirections, not separators.
				b.WriteByte(ch)
			case i > 0 && c[i-1] == '>':
				// >&1 / >&2 are file-descriptor duplication.
				b.WriteByte(ch)
			default:
				// A bare & is a background separator. Splitting keeps a
				// trailing command from hiding, and the read profile refuses
				// background execution because a diagnostic read never needs
				// it. &> and >& are handled above as redirections.
				background = true
				emit("&")
			}
		case '|':
			if i+1 < len(c) && c[i+1] == '|' {
				emit("||")
				i++
			} else {
				emit("|")
			}
		default:
			b.WriteByte(ch)
		}
	}
	if escaped {
		return nil, fmt.Errorf("trailing backslash")
	}
	if state != unquoted {
		return nil, fmt.Errorf("unterminated quote")
	}
	segs = append(segs, b.String())

	out := make([]string, 0, len(segs))
	for i, seg := range segs {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			// A command may end with ;, & or newline. It may not be empty
			// anywhere else, and it may not end with &&, || or |.
			if i == len(segs)-1 && i > 0 && in(trailingSep, ";", "&", "\n") {
				continue
			}
			return nil, fmt.Errorf("empty or unfinished segment")
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	if background {
		return nil, fmt.Errorf("background execution (&) cannot be verified read-only")
	}
	return out, nil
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
	segs, err := splitSegments(c)
	if err != nil {
		return RiskForbidden, "cannot prove this is read-only: " + err.Error()
	}
	for _, r := range destructive {
		if r.re.MatchString(c) {
			return RiskDestructive, r.why
		}
	}
	for _, m := range redirRe.FindAllStringSubmatch(c, -1) {
		target := m[2] + m[3] + m[4]
		if target != "/dev/null" && !strings.HasPrefix(target, "&") {
			return RiskChange, "writes output to " + target
		}
	}
	for _, m := range inputRedirRe.FindAllStringSubmatch(c, -1) {
		target := m[2] + m[3]
		if target != "" && target != "/dev/null" {
			return RiskChange, "reads input from " + target
		}
	}
	for _, seg := range segs {
		f := strings.Fields(seg)
		if len(f) == 0 {
			continue
		}
		// Do not strip VAR=value prefixes. An assignment such as
		// PATH=/var/lib/ember would make the next allowlisted word resolve to
		// a binary the agent can write; that is a command, not a read.
		if strings.Contains(f[0], "=") && !strings.HasPrefix(f[0], "=") {
			return RiskChange, "sets an environment variable before the command"
		}
		if f[0] == "sudo" {
			f = f[1:]
			for len(f) > 0 && strings.HasPrefix(f[0], "-") {
				f = f[1:]
			}
			if len(f) == 0 {
				return RiskForbidden, "sudo without a command"
			}
		}
		if f[0] == "timeout" && len(f) > 2 {
			f = f[2:]
		}
		name := f[0]
		if i := strings.LastIndex(name, "/"); i >= 0 {
			dir := name[:i]
			if dir == "" {
				dir = "/"
			}
			if !trustedBinDir(dir) {
				return RiskChange, "command path " + name + " is outside the trusted binary directories"
			}
			name = name[i+1:]
		}
		check, ok := readOnly[name]
		if !ok {
			return RiskChange, name + " may change the system"
		}
		if check != nil && !check(f[1:]) {
			return RiskChange, name + " with these arguments may change the system"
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
