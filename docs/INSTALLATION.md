# Installation and upgrade

[Documentation index](README.md)

## Requirements

- PHP 8.2 or newer, Composer 2, Git; PHP extensions ctype, curl, dom, fileinfo, filter, hash, mbstring, openssl, pcre, PDO, session, tokenizer, xml and an appropriate PDO database driver. Enable pcntl on Linux workers when available.
- SQLite for local development, or a dedicated MySQL-compatible database (including TiDB with compatible settings) or PostgreSQL. Only SQLite is exercised in CI. Use a dedicated application database; do not point Laravel migrations at a production ERP.
- One tool-calling model API account with a key and model ID.
- One connected messaging gateway (optional until end-to-end testing). ChiChi does not log in to social accounts itself.

No Node.js build is required for the current Blade dashboard. Composer downloads dependencies; lock versions should be pinned and reviewed for production (the repository currently has no committed composer.lock).

## Windows PowerShell

```powershell
git clone https://github.com/valentinohrynt/ChiChi.git
Set-Location ChiChi
php -v
php -m
composer --version
composer install
Copy-Item .env.example .env
php artisan key:generate
if (-not (Test-Path database/database.sqlite)) { New-Item database/database.sqlite -ItemType File }
php artisan migrate
php artisan chichi:import examples/business.json
php artisan serve --host=127.0.0.1 --port=8000
```

If PHP is not in PATH, use its full executable path, e.g. C:\xampp\php\php.exe. Enable extensions in the PHP CLI's php.ini (php --ini). Do not overwrite an existing .env or database.

In a second terminal in the project directory:

```powershell
php artisan queue:work database --queue=chatbot --timeout=150 --tries=10
```

In a third terminal:

```powershell
php artisan schedule:work
```

## Linux / macOS development

```bash
git clone https://github.com/valentinohrynt/ChiChi.git
cd ChiChi
composer install
cp .env.example .env
php artisan key:generate
touch database/database.sqlite
php artisan migrate
php artisan chichi:import examples/business.json
php artisan serve --host=127.0.0.1 --port=8000
```

Run the queue worker and scheduler in separate terminals, as above. The development server is not a production web server.

## MySQL / TiDB

Create a dedicated empty database and restricted application account; grant only the permissions required to migrate and run that schema. Example .env:

```dotenv
DB_CONNECTION=mysql
DB_HOST=127.0.0.1
DB_PORT=3306
DB_DATABASE=chichi
DB_USERNAME=chichi
DB_PASSWORD="replace-with-your-password"
```

For TiDB Cloud use the endpoint, port, username and TLS CA provided by the console (often port 4000, not 3306). Set MYSQL_ATTR_SSL_CA to the trusted CA file when required. Never disable certificate verification as a workaround. Verify connection and migrations in a separate staging database. PostgreSQL uses DB_CONNECTION=pgsql, port 5432 and DB_SSLMODE=require or stricter deployment-appropriate verification.

After database changes: php artisan config:clear, php artisan migrate, php artisan queue:restart. Restart the scheduler and web process if they are long-lived.

## First verification

1. GET http://127.0.0.1:8000/up returns 200.
2. Configure a model in .env ([Configuration](CONFIGURATION.md)); run php artisan chichi:probe-ai. This calls the real provider with synthetic text, may incur a small API charge, and sends no customer messages.
3. Create a private gateway JSON file, configure the gateway, and run php artisan chichi:gateways.
4. php artisan chichi:webhook-test CONNECTION_ID verifies signature and receiver reachability using APP_URL. Test from the actual gateway too.
5. Configure one allowed sandbox sender, enable the connection and CHICHI_ENABLED, restart worker, send one inbound message from a different account. Check chichi:status and the gateway inbox.
6. Replace unpublished sample data and publish only approved facts; see Business.
7. Configure admin credentials and open /admin on localhost or a protected HTTPS endpoint.

## Upgrade existing installation

Stop inbound delivery or disable ChiChi, stop workers and scheduler, back up the app database and APP_KEY separately, then:

```bash
git pull --ff-only origin main
composer install --no-interaction
php artisan config:clear
php artisan migrate --force
php artisan queue:restart
```

Review .env.example for new options; merge additions rather than replacing .env. Restart all processes. The migrations add quote/buffer/media metadata, runtime settings, catalog source and vector metadata, business requests, conversation controls and encrypted gateway overrides without deleting earlier rows. Optional integrations default to disabled. Review [catalog/vector setup](CATALOG.md) and [request setup](REQUESTS.md) after upgrade. New non-legacy conversation scope includes sender identity; pre-upgrade non-legacy history is retained in storage but not automatically injected into new turns, deliberately avoiding cross-sender leakage. Old queued rows may still use old scope; drain or reconcile before upgrades. Existing legacy GOWA scope is unchanged. Do not roll back migrations after new columns have been populated without a tested backup/restore plan.
