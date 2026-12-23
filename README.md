# OIDC Login Plugin for Navidrome

> **Maintainer wanted:** this plugin works, but I don't have time to maintain it. Want to take it over? [Open an issue](https://github.com/navidrome/oidc-plugin/issues/new).

[![Build](https://github.com/navidrome/oidc-plugin/actions/workflows/build.yml/badge.svg)](https://github.com/navidrome/oidc-plugin/actions/workflows/build.yml)
[![Latest](https://img.shields.io/github/v/release/navidrome/oidc-plugin)](https://github.com/navidrome/oidc-plugin/releases/latest/download/oidc-login.ndp)

**Attention: This plugin requires Navidrome 0.66.0 or later.**

Adds a "Sign in with X" button to the Navidrome login page for each configured OpenID Connect provider (Keycloak,
Authentik, Authelia, Dex, Google...). It uses the
[Auth capability](https://github.com/navidrome/navidrome/blob/master/plugins/README.md#auth) of Navidrome plugins.

## What it does

- Reads the provider's discovery document (`{issuer}/.well-known/openid-configuration`).
- Sends the browser to the provider with the authorization code flow, PKCE (`S256`), a `nonce` and Navidrome's `state`.
- On the way back, exchanges the code at the token endpoint (`client_secret_basic` or `client_secret_post`, as the
  provider supports) and checks the ID token: its RS256 or ES256 signature against the provider's JWKS (key chosen by
  `kid`, or the only key when the token has none), `iss`, `aud` and `azp`, `exp` and `iat` (2 minutes of clock skew), and
  the `nonce`. Algorithms come from the discovery document, limited to RS256 and ES256, so `none` and `HS256` tokens are
  refused.
- Reads the user's claims from the userinfo endpoint on every login, when the provider has one. They win over the same
  claims in the ID token. The login fails if the request fails, if the answer isn't plain JSON (signed or encrypted
  userinfo isn't supported), or if its `sub` isn't the one in the ID token.
- Tells Navidrome who the user is: the subject is `iss|sub`, so a renamed user still logs into the same account.
- Refuses a provider with an `https` issuer and an `http` endpoint, as the client secret would go out in plain text. For
  the same reason, it doesn't follow redirects, with one exception: the discovery document may redirect once, from
  `https` to `https`, on the same host and port, when only the path changes.
- Caches the discovery document and the JWKS in memory, for an hour after their last use. When a token names a `kid`
  the cached JWKS lacks, it fetches the JWKS again once, so key rotation works.

## Configuration

Configure it in Navidrome under Plugins → OIDC Login. `idps` is a list; each entry becomes one button:

| Field            | Required | Default                | Description                                                                    |
|------------------|----------|------------------------|--------------------------------------------------------------------------------|
| `id`             | yes      |                        | Login ID in the redirect URI, `[a-z0-9_-]{1,32}`                               |
| `label`          | yes      |                        | Button text                                                                    |
| `issuer`         | yes      |                        | Issuer URL, exactly as the discovery document's `issuer`                       |
| `clientId`       | yes      |                        | Client ID registered at the provider                                           |
| `clientSecret`   | no       |                        | Client secret; leave empty for a public client                                 |
| `scopes`         | no       | `openid profile email` | Scopes to request                                                              |
| `usernameClaim`  | no       | `preferred_username`   | Claim used as the Navidrome username. The login fails if it's missing          |

```json
{
  "idps": [
    {
      "id": "keycloak",
      "label": "Sign in with Keycloak",
      "issuer": "https://sso.example.com/realms/home",
      "clientId": "navidrome",
      "clientSecret": "change-me"
    }
  ]
}
```

Some providers don't send `preferred_username`: use `email` for Google, and `name` for Dex's static password users.

## Provider setup

Register a confidential (or public) client with this redirect URI, where `{id}` is the `id` of the entry:

```
https://navidrome.example.com/auth/plugin/oidc-login/{id}/callback
```

Navidrome builds it from the request, or from `BaseURL` when set, including any base path. The plugin ID is the
`.ndp` file name, `oidc-login` here, so don't rename the file.

## Installation

1. Download `oidc-login.ndp` from the [releases page](https://github.com/navidrome/oidc-plugin/releases), copy it to your Navidrome plugins folder (by
   default `<navidrome-data-directory>/plugins/`) and enable the plugin.
2. Set its configuration as above.
3. Choose which users may log in with it, under **Users Permission**. Navidrome refuses a login for any user not on the
   list, linked users included.
4. Choose what a first login does, under **Login Permission**. Both are off by default, and apply to every provider in
   `idps`:
   - **Link existing users** uses the Navidrome user with the same username. Turn it on only when the usernames of every
     provider are the same people as your Navidrome users: anyone who can pick a username at one of them can take over
     the Navidrome account with that name.
   - **Create new users** creates a user, who is never an admin. It needs the plugin allowed for **all users**.

Two Navidrome options, set in its configuration file or environment, also change plugin logins:

- `HidePasswordLogin = true` hides the password form on the login page. Open `/app/#/login?password` to show it again,
  for example when the provider is down. It only changes the page: Navidrome still accepts passwords.
- `AutoCreateUsers = false` stops every plugin from creating users, even with **Create new users** on.

The `http` permission uses `"requiredHosts": ["*"]`, as the provider address comes from the configuration and may be
on the local network.

## Example: Dex with Docker Compose

[Dex](https://dexidp.io) is a small OpenID Connect provider. This example runs it next to Navidrome, with one user, to
try the plugin on your own machine.

The files are in this folder: [docker-compose.yml](docker-compose.yml) and [dex.yaml](dex.yaml).

1. Clone this repository, and build the plugin in its root folder (see [Building](#building)). The compose file mounts
   it from there:

   ```bash
   make package
   ```

2. Change the client secret and the password in `dex.yaml`. This prints the hash of a new password:

   ```bash
   docker run --rm httpd:2-alpine htpasswd -nbBC 10 alice 'your-password' | cut -d: -f2
   ```

3. Start both servers, open http://localhost:4533 and create the admin user:

   ```bash
   docker compose up -d
   ```

4. Go to Plugins → OIDC Login, add an identity provider and fill in these values:

   | Field          | Value                                  |
   |----------------|----------------------------------------|
   | ID             | `dex`                                  |
   | Button Label   | `Sign in with Dex`                     |
   | Issuer URL     | `http://localhost:5556/dex`            |
   | Client ID      | `navidrome`                            |
   | Client Secret  | `change-me-client-secret`, or your own |
   | Scopes         | `openid profile email`                 |
   | Username Claim | `name`                                 |

5. Under **Users Permission**, turn on **Allow all users**. Under **Login Permission**, turn on **Create new users**.
   Save, then turn on **Enable** at the top of the page.

   ![The OIDC Login plugin page in Navidrome, configured for Dex, allowed for all users and to create users](.github/config-dex.png)

6. Log out and reload the page to see the new button. Click **Sign in with Dex**, and log in as `alice@example.com`
   with the password `change-me-password`, or your own. Navidrome creates the user `alice`, who is not an admin.

The issuer URL must be the same for your browser and for Navidrome. Dex shares Navidrome's network here, so
`http://localhost:5556/dex` reaches it from both, and Navidrome's service publishes both ports.

`localhost` only works from the same machine. On a real server, use addresses that both the browsers and Navidrome can
reach, in `issuer`, `redirectURIs` and the plugin's Issuer URL, and serve them over HTTPS.

## Building

```bash
make test
make package   # writes oidc-login.ndp
```

`make package` uses [TinyGo](https://tinygo.org/getting-started/install/) when it is installed, as the released plugin
does. Without it, it uses Go 1.25+, which makes a much larger file.

## Releasing

```bash
make release V=1.0.0          # stable
make release V=1.0.0 BETA=1   # v1.0.0-beta-1, marked as a pre-release
```

This runs the [Create Release](.github/workflows/create-release.yml) workflow. It tests and builds the plugin, pushes
the version and the tag, and leaves a draft release to review and publish.
