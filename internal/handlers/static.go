package handlers

import (
	"net/http"
	"strings"
)

// isBrowser returns true if the request appears to come from a web browser.
func isBrowser(r *http.Request) bool {
	ua := r.Header.Get("User-Agent")
	if ua == "" {
		return false
	}
	for _, b := range []string{"Mozilla", "Chrome", "Safari", "Firefox", "Edge", "Opera"} {
		if strings.Contains(ua, b) {
			return true
		}
	}
	return false
}

const pasteViewHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>__SLUG__</title>
<link rel="icon" href="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxMDAgMTAwIj48cmVjdCB3aWR0aD0iMTAwIiBoZWlnaHQ9IjEwMCIgcng9IjIwIiBmaWxsPSIjMTYxYjIyIi8+PHRleHQgeD0iNTAiIHk9IjY4IiBmb250LXNpemU9IjUwIiB0ZXh0LWFuY2hvcj0ibWlkZGxlIiBmaWxsPSIjMjJkM2VlIiBmb250LWZhbWlseT0ibW9ub3NwYWNlIiBmb250LXdlaWdodD0iYm9sZCI+TjwvdGV4dD48L3N2Zz4=">
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:'SF Mono',Monaco,'Courier New',monospace;font-size:15px;line-height:1.7;color:#e2e4e8;background:#0d1117;padding:0;margin:0}
.header{background:#161b22;padding:1rem 2rem;border-bottom:1px solid #30363d;display:flex;justify-content:space-between;align-items:center}
.header h1{font-size:1.1rem;color:#f0883e;font-weight:700;margin:0}
.header .meta{color:#8b949e;font-size:.85rem}
.header a{color:#58a6ff;text-decoration:none;font-weight:600}
.header a:hover{text-decoration:underline}
.raw-link{color:#58a6ff}
.content{padding:2rem;overflow-x:auto}
pre{margin:0;white-space:pre-wrap;word-wrap:break-word;font-size:15px}
.paste-img{max-width:100%;height:auto;border-radius:6px;display:block}
.binary{color:#8b949e}
.binary a{color:#58a6ff;text-decoration:none}
.keyword{color:#ff0000 !important;font-weight:bold !important}
.string{color:#00ff00 !important;font-weight:bold !important}
.comment{color:#ffff00 !important;font-weight:bold !important;font-style:italic}
.number{color:#00ffff !important;font-weight:bold !important}
.function{color:#ff00ff !important;font-weight:bold !important}
.operator{color:#ff8800 !important;font-weight:bold !important}
</style>
</head>
<body>
<div class="header">
<h1>__SLUG__</h1>
<div class="meta">
<a href="?raw=1" class="raw-link">raw</a> &middot; <a href="?raw=1" download="__SLUG__" class="raw-link">download</a> &middot; __SIZE__
</div>
</div>
<div class="content">
__CONTENT__
</div>
</body>
</html>`

const landingHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>naste | paste service</title>
<link rel="icon" href="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxMDAgMTAwIj48cmVjdCB3aWR0aD0iMTAwIiBoZWlnaHQ9IjEwMCIgcng9IjIwIiBmaWxsPSIjMTYxYjIyIi8+PHRleHQgeD0iNTAiIHk9IjY4IiBmb250LXNpemU9IjUwIiB0ZXh0LWFuY2hvcj0ibWlkZGxlIiBmaWxsPSIjMjJkM2VlIiBmb250LWZhbWlseT0ibW9ub3NwYWNlIiBmb250LXdlaWdodD0iYm9sZCI+TjwvdGV4dD48L3N2Zz4=">
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:'SF Mono',Monaco,'Courier New',monospace;font-size:15px;line-height:1.7;color:#e2e4e8;background:#0d1117;padding:2rem;max-width:800px;margin:0 auto;min-height:100vh}
h1{font-size:1.5rem;color:#22d3ee;margin-bottom:1.5rem;font-weight:700}
h2{font-size:1.1rem;color:#22d3ee;margin:2rem 0 1rem;font-weight:700}
p{color:#8b949e;margin-bottom:1rem}
a{color:#58a6ff;text-decoration:none}
a:hover{text-decoration:underline}
pre{background:#161b22;border:1px solid #30363d;border-radius:6px;padding:1rem;overflow-x:auto;margin:1rem 0;color:#d4d4d4}
.comment{color:#6a9955}
.kw{color:#569cd6}
.str{color:#ce9178}
.footer{margin-top:3rem;padding-top:1rem;border-top:1px solid #30363d;color:#8b949e;font-size:.85rem}
.drop{border:2px dashed #30363d;border-radius:6px;padding:2.5rem 1rem;text-align:center;cursor:pointer;margin:1.5rem 0;user-select:none;-webkit-user-select:none}
.drop.over,.drop.done{border-color:#22d3ee}
.drop.done{border-style:solid}
.drop-title{color:#e2e4e8;margin:0}
.drop-sub{color:#8b949e;margin:.25rem 0 0;font-size:.85rem}
.drop-status{margin:.5rem 0 0;min-height:1.2rem;word-break:break-all}
.drop-slug{background:#0d1117;color:#e2e4e8;border:1px solid #30363d;border-radius:4px;padding:.3rem .6rem;width:220px;font-family:inherit;font-size:.85rem;text-align:center}
.drop-slug:focus{outline:none;border-color:#22d3ee}
.drop-status button{background:#161b22;color:#58a6ff;border:1px solid #30363d;border-radius:4px;padding:.1rem .5rem;margin-left:.5rem;cursor:pointer;font-family:inherit;font-size:.85rem}
.drop-msg{margin:.25rem 0 0;color:#f85149;font-size:.85rem;min-height:1.2rem}
.warn{background:rgba(248,81,73,.1);border:1px solid #f85149;color:#f85149;border-radius:6px;padding:.75rem 1rem;margin-bottom:1.5rem;font-size:.9rem}
</style>
</head>
<body>
__STORAGE_WARNING__
<h1>naste — minimal paste service</h1>

<p>A self-hosted paste service for the command line. No database. No frameworks. Just files. Host your own for privacy or provide it as a free service to others.</p>

<div id="drop" class="drop">
<input type="file" id="file" hidden>
<p class="drop-title" id="title">drop a file here</p>
<p class="drop-sub">or tap to browse</p>
</div>
<p class="drop-status" id="status"></p>
<p class="drop-msg" id="msg"></p>

<h2>Quick Start</h2>
<pre><span class="comment"># Pipe any text</span>
<span class="kw">echo</span> <span class="str">"hello world"</span> | naste
<span class="comment"># → https://your-domain.com/abc123</span>

<span class="comment"># With a custom slug</span>
<span class="kw">cat</span> deploy.sh | naste --slug deploy

<span class="comment"># Private paste</span>
<span class="kw">cat</span> secrets.env | naste --private

<span class="comment"># Install via go</span>
go install github.com/semi710/naste/cmd/naste@latest

<span class="comment"># Or run with nix (no install needed)</span>
echo "hello world" | nix run github:semi710/naste#naste --
</pre>

<h2>No Binary? Use curl</h2>
<pre><span class="comment"># Pipe any text</span>
<span class="kw">echo</span> <span class="str">"hello world"</span> | curl --data-binary @- __HOST__/api/paste
<span class="comment"># → {"url":"__HOST__/abc123"}</span>

<span class="comment"># With a custom slug</span>
curl -H <span class="str">"X-Slug: deploy"</span> --data-binary @deploy.sh __HOST__/api/paste

<span class="comment"># Private paste (Basic Auth)</span>
curl -u user:pass -H <span class="str">"X-Private: true"</span> --data-binary @secrets.env __HOST__/api/paste
</pre>

<h2>Quick Alias</h2>
<p>naste-like behavior with a plain shell function, nothing to install:</p>
<pre><span class="comment"># add to ~/.zshrc or ~/.bashrc</span>
<span class="kw">naste</span>() { curl -s --data-binary @- __HOST__/api/paste | sed <span class="str">'s/.*"url":"\([^"]*\)".*/\1/'</span>; }

<span class="kw">echo</span> <span class="str">"hello"</span> | naste
<span class="comment"># → __HOST__/abc123</span>

<span class="comment"># delete (admin creds)</span>
<span class="kw">naste-rm</span>() { curl -s -u user:pass -X DELETE __HOST__/api/paste/<span class="str">"$1"</span>; }
<span class="kw">naste-rm</span> old-paste
</pre>

<h2>API Endpoints</h2>
<pre>POST   /api/paste         <span class="comment"># Create paste</span>
PUT    /api/paste/{slug}  <span class="comment"># Overwrite paste</span>
DELETE /api/paste/{slug}  <span class="comment"># Delete paste (admin, Basic Auth)</span>
GET    /api/pastes        <span class="comment"># List all pastes (admin, Basic Auth)</span>
GET    /{slug}            <span class="comment"># View paste (HTML in browser, raw with curl)</span>
GET    /{slug}?raw=1      <span class="comment"># Force raw text</span>
GET    /private/{slug}    <span class="comment"># Private paste (Basic Auth)</span>
GET    /health            <span class="comment"># Health check</span>
</pre>

<div class="footer">
<a href="https://naste.semi.sh">docs</a> &middot; <a href="https://github.com/semi710/naste">source on github</a>
</div>
<script>__LANDING_JS__</script>
</body>
</html>
`

const landingJS = `(function () {
	'use strict'
	var drop = document.getElementById('drop')
	var input = document.getElementById('file')
	var title = document.getElementById('title')
	var controls = document.getElementById('status')
	var msg = document.getElementById('msg')
	var pending = null

	var langByExt = {
		go: 'go', py: 'python', js: 'javascript', ts: 'typescript', rs: 'rust',
		c: 'c', h: 'c', cpp: 'cpp', java: 'java', rb: 'ruby', sh: 'bash',
		php: 'php', sql: 'sql', yaml: 'yaml', yml: 'yaml', json: 'json',
		toml: 'toml', xml: 'xml', html: 'html', css: 'css', md: 'markdown', nix: 'nix'
	}

	var errorText = {
		slug_exists: 'slug already exists',
		invalid_slug: 'invalid slug: use letters, digits, dots, dashes, underscores'
	}

	drop.addEventListener('click', function () { input.click() })
	drop.addEventListener('dragover', function (e) {
		e.preventDefault()
		drop.classList.add('over')
	})
	drop.addEventListener('dragleave', function () { drop.classList.remove('over') })
	drop.addEventListener('drop', function (e) {
		e.preventDefault()
		drop.classList.remove('over')
		if (e.dataTransfer.files.length > 0) stage(e.dataTransfer.files[0])
	})
	input.addEventListener('change', function () {
		if (input.files.length > 0) stage(input.files[0])
	})

	function stage(file) {
		pending = file
		drop.classList.add('done')
		title.textContent = file.name
		input.value = ''
		msg.textContent = ''
		showControls('', false)
	}

	function showControls(prev, exists) {
		controls.textContent = ''
		var slug = document.createElement('input')
		slug.type = 'text'
		slug.placeholder = 'custom slug (optional)'
		slug.className = 'drop-slug'
		slug.autocomplete = 'off'
		slug.spellcheck = false
		slug.value = prev
		var send = document.createElement('button')
		send.textContent = 'upload'
		send.onclick = function () { upload(pending, slug.value.trim()) }
		slug.onkeydown = function (e) {
			if (e.key === 'Enter') upload(pending, slug.value.trim())
		}
		controls.appendChild(slug)
		controls.appendChild(send)
		if (exists) {
			var ow = document.createElement('button')
			ow.textContent = 'overwrite'
			ow.onclick = function () { overwrite(pending, slug.value.trim()) }
			controls.appendChild(ow)
		}
	}

	function langHeaders(file) {
		var ext = file.name.split('.').pop().toLowerCase()
		return langByExt[ext] ? { 'X-Lang': langByExt[ext] } : {}
	}

	function upload(file, slug) {
		msg.textContent = 'uploading ' + file.name + '...'
		var headers = langHeaders(file)
		if (slug) headers['X-Slug'] = slug
		fetch('/api/paste', { method: 'POST', headers: headers, body: file })
			.then(function (res) {
				return res.json().then(function (body) {
					return { status: res.status, body: body }
				})
			})
			.then(function (r) {
				if (r.status === 409) {
					msg.textContent = 'slug already exists'
					showControls(slug, true)
					return
				}
				if (r.status !== 201) {
					msg.textContent = 'error: ' + (errorText[r.body.error] || r.body.error || r.status)
					return
				}
				done(r.body.url)
			})
			.catch(function (err) { msg.textContent = 'error: ' + err })
	}

	function overwrite(file, slug) {
		msg.textContent = 'overwriting ' + slug + '...'
		fetch('/api/paste/' + encodeURIComponent(slug), {
			method: 'PUT',
			headers: langHeaders(file),
			body: file
		})
			.then(function (res) {
				return res.json().then(function (body) {
					return { status: res.status, body: body }
				})
			})
			.then(function (r) {
				if (r.status !== 200) {
					msg.textContent = 'error: ' + (errorText[r.body.error] || r.body.error || r.status)
					return
				}
				done(location.origin + '/' + slug)
			})
			.catch(function (err) { msg.textContent = 'error: ' + err })
	}

	function done(url) {
		msg.textContent = ''
		controls.textContent = ''
		var link = document.createElement('a')
		link.href = url
		link.textContent = url
		controls.appendChild(link)
		var copy = document.createElement('button')
		copy.textContent = 'copy'
		copy.onclick = function () {
			navigator.clipboard.writeText(url).then(function () {
				copy.textContent = 'copied'
			})
		}
		controls.appendChild(copy)
	}
})()`
