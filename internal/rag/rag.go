// Package rag gives Ember a searchable library of Linux documentation.
//
// This is retrieval-augmented generation (RAG): the model is not
// retrained. Documents are split into chunks and indexed; at question
// time the best-matching chunks are handed to the model as context, with
// their source paths so answers can cite them.
//
// Ranking is BM25 keyword search (exact command and file names matter in
// sysadmin work, and it needs no extra model). If a local Ollama
// embedding model is configured, results are fused with semantic vector
// search (reciprocal rank fusion).
package rag

import (
	"compress/gzip"
	"context"
	"encoding/gob"
	"fmt"
	"html"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/CrystalRockMarket/ember/internal/llm"
)

type Chunk struct {
	Source string
	Title  string
	Text   string
}

type posting struct {
	Doc uint32
	TF  uint16
}

type Index struct {
	Built    time.Time
	Roots    []string
	Files    int
	Chunks   []Chunk
	Post     map[string][]posting
	DocLen   []uint16
	AvgLen   float64
	EmbModel string
	Vectors  [][]float32 // optional, unit-normalised
}

type Hit struct {
	Chunk
	ID    int
	Score float64
}

var exts = map[string]bool{".md": true, ".markdown": true, ".txt": true, ".rst": true, ".html": true, ".htm": true,
	".adoc": true, ".asciidoc": true, ".org": true, ".man": true, ".conf": true, ".1": true, ".2": true, ".3": true,
	".4": true, ".5": true, ".6": true, ".7": true, ".8": true, ".gz": true, "": true}

// Progress receives updates during a build: phase, done, total.
type Progress func(phase string, done, total int)

// Build indexes every supported file under roots.
func Build(ctx context.Context, roots []string, embedURL, embedModel string, prog Progress) (*Index, error) {
	if prog == nil {
		prog = func(string, int, int) {}
	}
	var files []string
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if n := d.Name(); strings.HasPrefix(n, ".") && p != root {
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext == ".gz" && !exts[strings.ToLower(filepath.Ext(strings.TrimSuffix(p, filepath.Ext(p))))] {
				return nil
			}
			base := strings.ToLower(d.Name())
			if base == "copyright" || strings.HasPrefix(base, "changelog") || strings.HasPrefix(base, "license") {
				return nil
			}
			if exts[ext] {
				if ext == "" && !looksText(p) {
					return nil
				}
				files = append(files, p)
			}
			if len(files)%200 == 0 {
				prog("scan", len(files), 0)
			}
			return nil
		})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no documents found (supported: .md .txt .html .rst .adoc man pages, optionally .gz)")
	}
	idx := &Index{Built: time.Now(), Roots: roots, Files: len(files), Post: map[string][]posting{}}
	for i, f := range files {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		text, title, err := extract(f)
		if err == nil && strings.TrimSpace(text) != "" {
			for _, c := range chunk(text, title, f) {
				idx.add(c)
			}
		}
		if i%10 == 0 || i == len(files)-1 {
			prog("read", i+1, len(files))
		}
	}
	var total int
	for _, l := range idx.DocLen {
		total += int(l)
	}
	idx.AvgLen = float64(total) / math.Max(1, float64(len(idx.DocLen)))

	if embedModel != "" {
		if !llm.OllamaUp(embedURL) {
			return nil, fmt.Errorf("rag.embed_model is %q but Ollama is not answering at %s", embedModel, embedURL)
		}
		idx.EmbModel = embedModel
		const batch = 32
		for s := 0; s < len(idx.Chunks); s += batch {
			e := min(len(idx.Chunks), s+batch)
			in := make([]string, 0, e-s)
			for _, c := range idx.Chunks[s:e] {
				in = append(in, c.Title+"\n"+c.Text)
			}
			vs, err := llm.Embed(ctx, embedURL, embedModel, in)
			if err != nil {
				return nil, fmt.Errorf("embedding: %w", err)
			}
			for _, v := range vs {
				idx.Vectors = append(idx.Vectors, normalize(v))
			}
			prog("embed", e, len(idx.Chunks))
		}
	}
	return idx, nil
}

func looksText(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 512)
	n, _ := f.Read(b)
	for _, c := range b[:n] {
		if c == 0 {
			return false
		}
	}
	return n > 0
}

func (idx *Index) add(c Chunk) {
	id := uint32(len(idx.Chunks))
	idx.Chunks = append(idx.Chunks, c)
	tf := map[string]int{}
	toks := Tokens(c.Title + " " + c.Title + " " + c.Text) // title counts double
	for _, t := range toks {
		tf[t]++
	}
	for t, n := range tf {
		idx.Post[t] = append(idx.Post[t], posting{id, uint16(min(n, 65535))})
	}
	idx.DocLen = append(idx.DocLen, uint16(min(len(toks), 65535)))
}

var tagRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)
var titleRe = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
var keepArgs = map[string]bool{"B": true, "I": true, "BR": true, "BI": true, "IR": true, "RB": true, "IB": true, "RI": true,
	"IP": true, "TP": true, "TQ": true, "OP": true, "SY": true, "UR": true, "MT": true, "Nm": true, "Fl": true, "Ar": true, "Nd": true, "Op": true, "It": true, "Pa": true, "Cm": true}

// manToText turns roff source into readable text with "#" headings.
func manToText(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if len(line) > 0 && (line[0] == '.' || line[0] == '\'') {
			macro, args, _ := strings.Cut(strings.TrimSpace(line[1:]), " ")
			switch {
			case strings.HasPrefix(macro, `\"`):
				continue
			case macro == "SH" || macro == "SS" || macro == "Sh" || macro == "Ss":
				b.WriteString("# " + strings.Trim(args, `"`) + "\n")
			case keepArgs[macro]:
				b.WriteString(strings.ReplaceAll(args, `"`, "") + "\n")
			}
			continue
		}
		b.WriteString(line + "\n")
	}
	return strings.NewReplacer(`\fB`, "", `\fI`, "", `\fR`, "", `\fP`, "", `\f(CW`, "", `\-`, "-", `\(aq`, "'", `\(dq`, `"`,
		`\(em`, "—", `\(en`, "–", `\(bu`, "•", `\e`, `\`, `\&`, "", `\ `, " ", `\%`, "").Replace(b.String())
}

func extract(p string) (string, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	var r io.Reader = f
	name := p
	if strings.HasSuffix(p, ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return "", "", err
		}
		defer gz.Close()
		r = gz
		name = strings.TrimSuffix(p, ".gz")
	}
	b, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return "", "", err
	}
	s := string(b)
	title := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	switch ext := strings.ToLower(filepath.Ext(name)); {
	case ext == ".html" || ext == ".htm":
		if m := titleRe.FindStringSubmatch(s); m != nil {
			title = strings.TrimSpace(html.UnescapeString(m[1]))
		}
		s = strings.NewReplacer("<h1", "\n# <h1", "<h2", "\n## <h2", "<h3", "\n### <h3", "<p", "\n\n<p", "<li", "\n- <li", "<pre", "\n\n<pre", "<br", "\n<br", "<tr", "\n<tr").Replace(s)
		s = html.UnescapeString(tagRe.ReplaceAllString(s, ""))
	case len(ext) == 2 && ext[1] >= '1' && ext[1] <= '8' || ext == ".man":
		s = manToText(s)
		title = "man " + title
	}
	return s, title, nil
}

var headRe = regexp.MustCompile(`^(#{1,4})\s+(.+)$|^([A-Z][A-Z0-9 _/-]{3,60})$`)

// chunk splits text into ~300-word passages that keep their heading.
func chunk(text, docTitle, src string) []Chunk {
	const target, overlap, minWords = 300, 40, 40
	var out []Chunk
	heading := docTitle
	var buf []string
	flush := func(keepOverlap bool) {
		if len(buf) < 8 {
			if !keepOverlap {
				buf = nil
			}
			return
		}
		out = append(out, Chunk{Source: src, Title: heading, Text: strings.Join(buf, " ")})
		if keepOverlap && len(buf) > overlap {
			buf = append([]string{}, buf[len(buf)-overlap:]...)
		} else {
			buf = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if m := headRe.FindStringSubmatch(l); m != nil && len(l) < 100 {
			if len(buf) >= minWords { // tiny sections merge into the next one
				flush(false)
			}
			h := m[2]
			if h == "" {
				h = m[3]
			}
			heading = docTitle + " › " + strings.TrimSpace(h)
			continue
		}
		buf = append(buf, strings.Fields(l)...)
		if len(buf) >= target {
			flush(true)
		}
	}
	flush(false)
	return out
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and are as at be but by for from has have if in into is it its of on or that the their then there these this to was were will with you your can not no so than which when what how use used using may also such each other more only one two should would could do does") {
		stop[w] = true
	}
}

// Tokens lowercases and splits text, keeping things like
// "/etc/fstab", "systemctl", "ssh_config" and "-p" useful.
func Tokens(s string) []string {
	var out []string
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '/')
	})
	for _, w := range f {
		w = strings.Trim(w, ".-/")
		if len(w) < 2 || len(w) > 60 || stop[w] {
			continue
		}
		out = append(out, w)
		if strings.ContainsAny(w, "/._-") { // also index the parts
			for _, p := range strings.FieldsFunc(w, func(r rune) bool { return r == '/' || r == '.' || r == '_' || r == '-' }) {
				if len(p) >= 2 && !stop[p] && p != w {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// Search returns the top k chunks for a query.
func (idx *Index) Search(ctx context.Context, q string, k int, embedURL string) []Hit {
	bm := idx.bm25(q, max(k*4, 20))
	if idx.EmbModel == "" || len(idx.Vectors) != len(idx.Chunks) {
		if len(bm) > k {
			bm = bm[:k]
		}
		return bm
	}
	vs, err := llm.Embed(ctx, embedURL, idx.EmbModel, []string{q})
	if err != nil {
		if len(bm) > k {
			bm = bm[:k]
		}
		return bm
	}
	qv := normalize(vs[0])
	type sc struct {
		i int
		s float64
	}
	var sem []sc
	for i, v := range idx.Vectors {
		sem = append(sem, sc{i, dot(qv, v)})
	}
	sort.Slice(sem, func(a, b int) bool { return sem[a].s > sem[b].s })
	fused := map[int]float64{}
	for r, h := range bm {
		fused[h.ID] += 1 / float64(60+r)
	}
	for r := 0; r < len(sem) && r < max(k*4, 20); r++ {
		fused[sem[r].i] += 1 / float64(60+r)
	}
	var hits []Hit
	for i, s := range fused {
		hits = append(hits, Hit{idx.Chunks[i], i, s})
	}
	sort.Slice(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	if len(hits) > k {
		hits = hits[:k]
	}
	return hits
}

func (idx *Index) bm25(q string, k int) []Hit {
	const k1, b = 1.2, 0.75
	N := float64(len(idx.Chunks))
	scores := map[uint32]float64{}
	seen := map[string]bool{}
	for _, t := range Tokens(q) {
		if seen[t] {
			continue
		}
		seen[t] = true
		ps := idx.Post[t]
		if len(ps) == 0 {
			continue
		}
		idf := math.Log(1 + (N-float64(len(ps))+.5)/(float64(len(ps))+.5))
		for _, p := range ps {
			tf := float64(p.TF)
			dl := float64(idx.DocLen[p.Doc])
			scores[p.Doc] += idf * tf * (k1 + 1) / (tf + k1*(1-b+b*dl/idx.AvgLen))
		}
	}
	hits := make([]Hit, 0, len(scores))
	for d, s := range scores {
		hits = append(hits, Hit{idx.Chunks[d], int(d), s})
	}
	sort.Slice(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	if len(hits) > k {
		hits = hits[:k]
	}
	return hits
}

func normalize(v []float32) []float32 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	n := float32(math.Sqrt(s))
	if n == 0 {
		return v
	}
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x / n
	}
	return out
}

func dot(a, b []float32) float64 {
	var s float64
	for i := range a {
		if i < len(b) {
			s += float64(a[i]) * float64(b[i])
		}
	}
	return s
}

func (idx *Index) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	if err := gob.NewEncoder(gz).Encode(idx); err != nil {
		f.Close()
		return err
	}
	gz.Close()
	if err := f.Close(); err != nil {
		return err
	}
	os.Chmod(tmp, 0o644)
	return os.Rename(tmp, path)
}

func Load(path string) (*Index, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var idx Index
	if err := gob.NewDecoder(gz).Decode(&idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

// Format renders hits as context for the model, with citations.
func Format(hits []Hit, maxChars int) string {
	var b strings.Builder
	for i, h := range hits {
		t := h.Text
		if len(t) > 1800 {
			t = t[:1800] + "…"
		}
		fmt.Fprintf(&b, "[%d] %s\n    source: %s\n%s\n\n", i+1, h.Title, h.Source, t)
		if b.Len() > maxChars {
			break
		}
	}
	return b.String()
}
