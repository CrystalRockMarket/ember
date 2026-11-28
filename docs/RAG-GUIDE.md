# Teaching Ember Linux: the documentation library (RAG)

## First, the right words

You're not **training** DeepSeek. Training (and its smaller cousin, **fine-tuning**) changes a model's internal weights. That's expensive and slow, it goes stale, and it can't tell you where an answer came from.

What Ember does is **RAG: retrieval-augmented generation.** The usual verbs are:

- **ingesting** or **indexing** documents: splitting them into passages and building a search index;
- **retrieval**: finding the passages most relevant to the current problem;
- **grounding**: handing those passages to the model as context, so its answer is based on *your* documents. It cites them as `[1]`, `[2]` with file paths.

So the accurate sentence is: *"I indexed a Linux documentation library, and Ember grounds DeepSeek on it with RAG."*

Why this beats fine-tuning for a sysadmin:

- You can update it in seconds (re-ingest), with no training runs.
- Answers can point to their source, so you can check them.
- Your own runbooks become first-class knowledge the day you write them.
- It works the same with DeepSeek or a small local model.

## How Ember's library works

1. `ember docs ingest` walks your folders and reads `.md .txt .rst .adoc .org .html`, man pages (`.1`–`.8`, including `.gz`) and extensionless text files. It skips `copyright`, `changelog*` and `license*` noise.
2. Each document is split at its headings into passages of about 300 words, with a 40-word overlap so nothing is cut mid-thought. Each passage keeps its heading ("man systemd.service › RESTART").
3. Passages go into a **BM25** keyword index. BM25 is the classic search-engine ranking, and it's ideal for sysadmin text, where exact names like `StartLimitBurst`, `/etc/fstab` or `ss -tlnp` matter most. Paths and flags are indexed whole *and* by their parts.
4. **Optional:** if you run a local embedding model (`nomic-embed-text` through Ollama), each passage also gets a meaning vector. Searches then blend keyword and semantic results (reciprocal rank fusion). This helps with vague questions ("why is my box slow at night?").
5. The index is saved to `/var/lib/ember/docs/index.gob.gz`. When the model calls its `search_docs` tool, Ember returns the top passages (6 by default, `rag.top_k`) with their source paths.

## Step 1: collect

Put everything under one folder, e.g. `/srv/ember-docs/`, in sub-folders by source:

```
/srv/ember-docs/
├── runbooks/        ← your own notes. The most valuable thing you can add.
├── ubuntu-server/   ← Ubuntu Server documentation
├── debian-handbook/ ← The Debian Administrator's Handbook (HTML)
├── vendors/         ← nginx, PostgreSQL, Docker, Nextcloud, Plex... whatever you run
└── security/        ← Ubuntu security notices you care about, CIS notes, hardening guides
```

Good sources:

- **The server's own man pages**: `/usr/share/man`. Ingest them directly. They match the exact versions installed, which beats anything from the web.
- **Ubuntu Server documentation**: Canonical publishes it online and keeps its source on GitHub. Clone or mirror it.
- **The Debian Administrator's Handbook**: free to download as HTML or EPUB (convert EPUB with pandoc).
- **The Arch Wiki**: superb depth, but Arch-specific in places (package names, paths). Use it for concepts like systemd, networking and filesystems.
- **Upstream docs** for every service you host. Most are Markdown or HTML in their Git repos.
- **Your runbooks and post-mortems.** Ember gets genuinely *yours* through these: "how we restore Nextcloud", "the Plex transcoder fills /tmp", client-specific quirks.

Respect licences: mirroring docs for private use on your own server is generally fine, but check before you redistribute a bundled library to customers.

## Step 2: convert to text

Ember reads text formats directly. For everything else:

```sh
sudo apt install poppler-utils pandoc        # pdftotext, pandoc
pdftotext -layout guide.pdf guide.txt        # PDFs
pandoc book.epub -t gfm -o book.md           # EPUB, DOCX → Markdown
wget --mirror --convert-links --no-parent --adjust-extension https://example.org/docs/   # a docs website → HTML
```

HTML is fine as-is. Ember strips tags, scripts and styles and keeps the headings.

## Step 3: ingest

```sh
sudo ember docs ingest /srv/ember-docs /usr/share/man
```

You'll see the ring fill as it scans, reads and saves. A few thousand files take seconds. Ember remembers the folders, so after adding documents you only run:

```sh
sudo ember docs ingest          # rebuild from the same folders
ember docs stats
```

## Step 4: test it like a librarian

Write down 20 real questions from your own work and run each one:

```sh
ember docs search "limit how often a crashing service restarts"
ember docs search "find what is listening on port 8080"
ember docs search "rotate nginx logs daily keep 14"
```

If the right passage isn't in the top 3, the fix is nearly always **better documents, not a better model**:

- Add the missing doc, or write a two-paragraph runbook that uses the words *you* use.
- Give runbook sections specific headings: `## nginx: 502 Bad Gateway after PHP-FPM upgrade`.
- Include exact error messages, unit names, paths and commands. Those are what keyword search matches on.
- One topic per section. Long mixed pages retrieve poorly.

Then ask Ember directly and check it cites the passage:

```sh
sudo ember ask "nginx returns 502 after the PHP upgrade, what should I check?"
```

## Step 5 (optional): semantic search

```sh
ember local assess              # see what this hardware can run
sudo ember local install        # installs Ollama + recommended model + nomic-embed-text
sudo ember docs ingest          # rebuild with embeddings
```

This needs a few hundred MB of RAM while indexing and searching, so it's worth it on a machine with 8 GB or more. Keyword search alone is already strong for Linux docs.

## Keeping it fresh

- Re-ingest after adding docs. A weekly cron on your own account is fine, e.g. `sudo ember docs ingest`.
- When Ember solves something new in `sudo ember chat`, ask it to write a runbook entry, review it, and save it to `runbooks/`. That's how the library learns from your servers.

## Where fine-tuning *would* make sense

Only if you need a model to adopt a very specific output style or skill that prompting and retrieval can't produce, and you have hundreds of high-quality examples. For "know Linux and know my systems", RAG is the right tool.
