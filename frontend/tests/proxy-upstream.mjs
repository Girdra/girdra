// Stands in for the API in nginx-proxy.test.sh: reports what it receives and keeps events open.
import { createServer } from 'node:http'

createServer((request, response) => {
  if (request.url.startsWith('/api/v1/events')) {
    response.writeHead(200, { 'Content-Type': 'text/event-stream' })
    response.write('data: live\n\n')
    return
  }
  let bytes = 0
  request.on('data', (chunk) => (bytes += chunk.length))
  request.on('end', () => {
    const { headers } = request
    const seen = [
      headers['x-real-ip'],
      headers['x-forwarded-for'],
      headers['x-forwarded-proto'],
      headers.host,
      headers['x-forwarded-host'],
      headers.forwarded,
      bytes,
    ]
    response.end(`${seen.map((value) => value ?? '-').join(' ')}\n`)
  })
}).listen(8080)
