A lightweight, reliable and private file-sharing application for musicians and music producers.

## Requirements

- Go 1.25+
- Docker (for local Postgres and MinIO via docker-compose)

## Environment variables

| Variable | Required | Description |
|---|---|---|
| `DATABASE_URL` | Yes | Postgres connection string, e.g. `postgres://user:pass@host/db?sslmode=disable` |
| `JWT_SECRET` | Yes | Secret key used to sign session tokens |
| `STORAGE_DIR` | No | Local directory for uploaded files when R2 isn't configured. Defaults to `./data/uploads` |
| `R2_ACCOUNT_ID` | No | Cloudflare account ID; enables R2 storage. Set all four `R2_*` vars or none |
| `R2_ACCESS_KEY_ID` | No | R2 API access key ID |
| `R2_SECRET_ACCESS_KEY` | No | R2 API secret access key |
| `R2_BUCKET` | No | R2 bucket name |

## Running locally

Start the database and local object storage:

```sh
make compose-up
```

Run the server:

```sh
DATABASE_URL=postgres://postgres:postgres@localhost:5432/livery_stable?sslmode=disable \
JWT_SECRET=your-secret-here \
go run ./cmd
```

Migrations run automatically on startup.

## Creating the owner account

There is no public registration. Create an account that can log in with:

```sh
DATABASE_URL=postgres://postgres:postgres@localhost:5432/livery_stable?sslmode=disable \
go run ./cmd create-owner --email you@example.com
```

The command prompts for a password of at least 12 characters.

## Deploying

The app runs on [Fly.io](https://fly.io) with Fly Managed Postgres, and stores audio in Cloudflare R2. Settings are in `fly.toml`.

### First-time setup

1. **Install the Fly CLI and log in.**

   ```sh
   brew install flyctl
   fly auth login
   ```

2. **Create the app.** Names are shared across all of Fly, so if `livery-stable` is taken, choose another and update `app` in `fly.toml`.

   ```sh
   fly apps create livery-stable
   ```

3. **Create the database.** Note the cluster ID it reports, also shown by `fly mpg list`. The output includes the database password.

   ```sh
   fly mpg create --name livery-stable-db --region sjc --plan dev-256 --pg-major-version 16
   ```

4. **Create the storage bucket.** In the Cloudflare dashboard, create an R2 bucket and leave public access off. Then create an R2 API token with **Object Read & Write** permission for that bucket only.

5. **Add the secrets.** Run this, paste the four lines with your values, then press Enter and Ctrl-D. This keeps them out of your shell history.

   ```sh
   fly secrets import --stage
   ```

   ```
   R2_ACCOUNT_ID=...
   R2_ACCESS_KEY_ID=...
   R2_SECRET_ACCESS_KEY=...
   R2_BUCKET=...
   ```

   Then generate the key that signs login sessions, and connect the database, which sets `DATABASE_URL`:

   ```sh
   echo "JWT_SECRET=$(openssl rand -hex 32)" | fly secrets import --stage
   fly mpg attach <CLUSTER_ID> --app livery-stable --hide-connection-string
   fly secrets list
   ```

   The list should show all six names. If every `R2_*` name is missing, the app stores uploads on temporary disk and they are lost on the next deploy.

6. **Deploy.** `--ha=false` runs one machine instead of two.

   ```sh
   fly deploy --ha=false
   ```

7. **Create your account.** `--pty` keeps the password hidden as you type.

   ```sh
   fly ssh console --pty -C "livery-stable create-owner --email you@example.com"
   ```

### Checking a deploy

```sh
APP=https://livery-stable.fly.dev
curl $APP/healthz

# Log in; prompts for the password and saves the session to a temporary file.
COOKIES=$(mktemp)
read -rs "PASSWORD?Password: "
printf '{"email":"you@example.com","password":"%s"}' "$PASSWORD" | curl -i -c $COOKIES -d @- $APP/auth/login
unset PASSWORD

curl -b $COOKIES -F "file=@song.m4a" $APP/files
curl -b $COOKIES -X DELETE $APP/files/<FILE_ID>
rm $COOKIES
```

These commands are for zsh. A password containing `"` or `\` needs escaping for JSON.

- The login response's `Set-Cookie` line should include `Secure`.
- After the upload, the file should appear in the bucket in the Cloudflare dashboard. After the delete, it should disappear.

### Later deploys

Run `fly deploy`. Migrations run on startup. With one machine, expect a brief interruption. Use `fly logs` if something goes wrong.

### Database backups

The Developer plan makes one full backup a day and keeps it for **one day**, so a mistake noticed later can't be undone from it. Keep your own copies too. With `fly mpg proxy <CLUSTER_ID>` running in another terminal, run the following with a `pg_dump` of version 16 or later. It prompts for the database password, which is in the cluster's connection details on the Fly dashboard:

```sh
pg_dump -h localhost -p 16380 -U fly-user -d fly-db -Fc -f livery-stable-$(date +%F).dump
```

Adjust the user and database if you chose others when attaching. Keep the file private, since it contains account details. It doesn't include audio, which is only in R2.

To test a restore, load a backup into a new cluster. It's billed separately, so delete it afterwards:

```sh
fly mpg backup list <CLUSTER_ID> --all
fly mpg restore <CLUSTER_ID> --backup-id <BACKUP_ID> --name livery-stable-restore-test
```

## Make recipes

| Recipe | Description |
|---|---|
| `make test` | Start the database (if needed) and run the test suite |
| `make lint` | Run static analysis |
| `make compose-up` | Start local Postgres and MinIO containers and wait until ready |
| `make compose-down` | Stop local Postgres and MinIO containers |
| `make build` | Build a production Docker image |
