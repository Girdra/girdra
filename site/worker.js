// Cloudflare Worker behind girdra.dev and girdra.com.
// The Go tools read the go-import tag to find the repository of girdra.dev/girdra. Moving the
// repository only means changing REPOSITORY: the module path stays the same.
const MODULE = 'girdra.dev/girdra'
const REPOSITORY = 'https://github.com/NyeKo-ItL/girdra'

const HEADERS = {
  'content-type': 'text/html; charset=utf-8',
  'cache-control': 'public, max-age=300',
  'content-security-policy':
    "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'",
  'referrer-policy': 'no-referrer',
  'strict-transport-security': 'max-age=31536000',
  'x-content-type-options': 'nosniff',
}

const GO_PAGE = `<!DOCTYPE html>
<html lang="en"><head>
<meta charset="utf-8">
<title>${MODULE}</title>
<meta name="go-import" content="${MODULE} git ${REPOSITORY}">
<meta name="go-source" content="${MODULE} ${REPOSITORY} ${REPOSITORY}/tree/main{/dir} ${REPOSITORY}/blob/main{/dir}/{file}#L{line}">
</head><body>Go module ${MODULE}</body></html>
`

const HOME_PAGE = `<!DOCTYPE html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Girdra</title>
<style>body{font:1.1rem/1.6 system-ui,sans-serif;max-width:36rem;margin:20vh auto;padding:0 1.5rem;color-scheme:light dark}</style>
</head><body>
<h1>Girdra</h1>
<p>Self-hosted tasks, lists and workspaces, with an API and an MCP server for your AI assistants.</p>
<p>The first open source release is being prepared.</p>
</body></html>
`

function page(body, status = 200) {
  return new Response(body, { status, headers: HEADERS })
}

function redirect(location, status) {
  return new Response(null, {
    status,
    headers: { location, 'cache-control': 'public, max-age=300' },
  })
}

export default {
  fetch(request) {
    const url = new URL(request.url)
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response('Method not allowed\n', { status: 405, headers: { allow: 'GET, HEAD' } })
    }

    const host = url.hostname.replace(/^www\./, '')
    if (url.protocol === 'http:' || host !== url.hostname) {
      return redirect(`https://${host}${url.pathname}${url.search}`, 301)
    }
    // Temporary: girdra.com becomes the product site.
    if (host === 'girdra.com') return redirect('https://girdra.dev/', 302)

    const isModule = url.pathname === '/girdra' || url.pathname.startsWith('/girdra/')
    if (isModule && url.searchParams.get('go-get') === '1') return page(GO_PAGE)
    if (isModule) return redirect(REPOSITORY, 302)
    if (url.pathname === '/') return page(HOME_PAGE)
    return page('<!DOCTYPE html><title>Not found</title>Not found\n', 404)
  },
}
