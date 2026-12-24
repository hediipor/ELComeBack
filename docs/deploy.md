# Deploying (Cloud Run + Neon)

One container holds everything: the backend also serves the barber app, so there is one address, one
deploy, and the session cookie works without a custom domain. The same image runs on any server with
Docker, so moving hosts later changes nothing in the code.

**Not run yet.** The image was built and tested locally; the commands below were written from the gcloud
help and have not been run against a real project.

## Before the first real client

Client names and phone numbers are personal data. Tunisian law (organic law 2004-63) asks for a prior
declaration to the INPDP, and an authorisation to store the data outside Tunisia, which Cloud Run, Neon and
Google Wallet all do. A replacement bill (095/2025) was still in committee when this was written. Confirm
with the INPDP or a lawyer; test with your own numbers until then.

## 1. Database

1. Create a project on [Neon](https://neon.tech) in a European region and copy the connection string.
2. Create the tables: `DATABASE_URL='<connection string>' make -e migrate` (`-e` lets it win over `.env`).

Never run `make seed` there: the demo password is public.

## 2. Secrets

Use new values, never the ones from your local `.env`. Changing `HMAC_KEY` later kills every card, so save
a copy somewhere safe.

```bash
gcloud config set project <project-id>
gcloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com cloudscheduler.googleapis.com

printf %s '<connection string>'  | gcloud secrets create database-url --data-file=-
openssl rand -hex 32 | tr -d '\n' | gcloud secrets create hmac-key --data-file=-
openssl rand -hex 32 | tr -d '\n' | gcloud secrets create reminder-secret --data-file=-
gcloud secrets create wallet-key --data-file="$HOME/.config/raj3a/wallet-key.json"

# An identity that can read these four secrets and nothing else
gcloud iam service-accounts create raj3a-run
for s in database-url hmac-key reminder-secret wallet-key; do
  gcloud secrets add-iam-policy-binding $s --role=roles/secretmanager.secretAccessor \
    --member="serviceAccount:raj3a-run@<project-id>.iam.gserviceaccount.com"
done
```

Use a separate Google Wallet issuer account from local testing (see [google-wallet.md](google-wallet.md)).

## 3. Deploy

From the repository root. Run it again to ship a new version.

```bash
gcloud run deploy raj3a --source . --region europe-west1 --allow-unauthenticated --max-instances 1 \
  --service-account raj3a-run@<project-id>.iam.gserviceaccount.com \
  --set-env-vars GOOGLE_WALLET_ISSUER_ID=<issuer id>,GOOGLE_WALLET_LOGO_URL=<https logo>,GOOGLE_WALLET_KEY_FILE=/secrets/wallet-key.json \
  --set-secrets DATABASE_URL=database-url:latest,HMAC_KEY=hmac-key:latest,REMINDER_SECRET=reminder-secret:latest,/secrets/wallet-key.json=wallet-key:latest
```

`--max-instances 1` keeps the login and join rate limits correct: they are counted in memory.
Run `make migrate` against Neon first whenever a release adds a file in `db/migrations/`.

## 4. Daily reminders

```bash
gcloud scheduler jobs create http raj3a-reminders --location europe-west1 \
  --schedule "0 11 * * *" --time-zone Africa/Tunis --http-method POST --attempt-deadline 180s \
  --uri https://<service address>/internal/reminders/run \
  --headers "X-Reminder-Secret=$(gcloud secrets versions access latest --secret reminder-secret)"
```

## 5. Open a shop

```bash
DATABASE_URL='<connection string>' make -e add-shop ARGS='-slug salon-ali -name "صالون علي" -email ali@example.com -at "36.80, 10.18"'
```

It prints the password once. Give the barber the service address; clients join at `/j/salon-ali`, which is
what the QR by the mirror should open. If a barber's phone is lost, `make -e reset-password ARGS='-email ...'`
logs out every device.

## 6. Check

Open the address, log in, join with your own number, scan, stamp, and see the card change.
