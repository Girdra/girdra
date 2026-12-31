# HTTP API

The interface uses this API for everything, under `/api/v1`. Girdra has no public release yet: a route can still change.

## Reference

Each instance serves its own reference, always in step with its version:

- `/api/docs`: pages to read and try the routes;
- `/api/openapi.json` and `/api/openapi.yaml`: the OpenAPI 3.1 document.

They need no sign-in and contain no data. A few routes are not in the document, because they carry files or streams:

| Route | Use |
| --- | --- |
| `POST /api/v1/attachments` | Upload a file, as `multipart/form-data`. |
| `GET /api/v1/attachments/{id}/preview` | Read a file. |
| `GET /api/v1/events` | [Live events](architecture.md#live-events). |
| `GET /api/v1/sync/…` | Copy of the items kept by the interface. |

The routes of sign-in, under `/api/auth`, are not in the document either.

## Authentication

There are no personal API keys. A script signs in like the interface, with an e-mail address and a password:

```sh
girdra=http://localhost:8080 # the public address, exactly
curl --fail --cookie-jar cookies.txt --header "Origin: $girdra" --json @login.json "$girdra/api/auth/password/login"
curl --fail --cookie cookies.txt --cookie-jar cookies.txt --request POST "$girdra/api/auth/refresh"
```

`login.json` holds `{"email": "…", "password": "…"}`. Keep it and `cookies.txt` readable by you only.

The second command answers with an `accessToken`, valid for 15 minutes. Send it with each request:

```sh
curl --fail --header "Authorization: Bearer $token" "$girdra/api/v1/lists"
```

Call `/api/auth/refresh` again to get another one. Each call replaces the cookie, so keep the new one. The session ends
90 days after the sign-in.

The API applies the [role](accounts.md#members-and-roles) of the person. The tokens of the [MCP server](mcp.md) only work
on `/mcp`.

## Rules

- **Versions.** Each object has a `version`. A change sends the version that was read. If the object changed meanwhile, the
  answer is `409`: read it again, then retry.
- **Strict input.** An unknown property or query parameter is refused with `422`. Build the body from the schema of the
  route instead of sending back what you read.
- **Errors** use `application/problem+json`. Rely on the status, not on the text.
- **Archive.** Items, lists, folders and spaces are archived and can be restored.
- **Safe retries.** Creating an item accepts an `idempotencyKey`: the same request sent twice creates one item.
- **Dates** are in UTC, in the RFC 3339 format.
- **Identifiers** are stable. Names and labels are not: never use them as keys.
- **Correlation.** Each answer has an `X-Correlation-ID`, also written in the log of the API.
