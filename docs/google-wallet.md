# Google Wallet setup (manual steps)

About 20 minutes. Free. Steps checked against Google's docs (pages dated 2026-11-19).

You end up with three values for `.env`: an issuer ID, a key file and a logo URL.

## 1. Create the issuer account

1. Open the [Google Pay & Wallet console](https://pay.google.com/business/console) and sign in with the
   Google account that should be the admin.
2. Fill in the public business name (e.g. `Raj3a`) and accept the terms and privacy policy.
3. In the **Google Wallet API** card click **Create a pass**, then **Build your first pass**, and accept
   the Google Wallet API terms.
4. On the Google Wallet API dashboard, copy the **Issuer ID** (a long number).

## 2. Create the service account

1. Open the [Google Cloud console](https://console.cloud.google.com/) and create a project (e.g. `raj3a`)
   or pick one.
2. Open [Google Wallet API](https://console.cloud.google.com/marketplace/product/google/walletobjects.googleapis.com)
   with that project selected and click **Enable**.
3. Open [Create service account](https://console.cloud.google.com/iam-admin/serviceaccounts/create).
   Name it `raj3a-wallet`, note its email address, click **Done**. It needs no Cloud roles.
4. Open the new service account, go to **Keys** → **Add key** → **Create new key** → **JSON** → **Create**.
   A `.json` file downloads.

**That file is a secret.** Keep it outside this repository, for example:

```bash
mkdir -p ~/.config/raj3a
```

```bash
mv ~/Downloads/<downloaded-file>.json ~/.config/raj3a/wallet-key.json
```

```bash
chmod 600 ~/.config/raj3a/wallet-key.json
```

## 3. Let the service account use your issuer account

1. Back in the [Google Pay & Wallet console](https://pay.google.com/business/console), click **Users** in
   the left menu.
2. Click **Invite a user**, paste the service account's email, set **Access level** to **Developer**,
   click **Invite**.

## 4. Demo mode (where you start)

A new issuer account is in **demo mode**:

- Only these Google accounts can save your cards: users with the Admin or Developer role on the issuer
  account, and accounts you add as **test accounts** in the Google Wallet console.
- Card titles show **[TEST ONLY]**.

So add the Google account on your Android test phone as a test account (in the Google Wallet API section
of the console).

## 5. Configure the backend

The logo must be a **public HTTPS** image URL, because Google's servers download it (`localhost` will not
work). A square PNG, about 660×660, works. `barber-app/public/icon-512.png` is fine for testing once it is
uploaded somewhere public.

In `.env`:

```
GOOGLE_WALLET_ISSUER_ID=3388000000000000000
GOOGLE_WALLET_KEY_FILE=/home/you/.config/raj3a/wallet-key.json
GOOGLE_WALLET_LOGO_URL=https://example.com/logo.png
```

Leave all three empty to run without Google Wallet.

Use a different issuer account (or reset the cards) for production than for local testing: card IDs are
built from database IDs, so two databases on one issuer would overwrite each other's cards.

## 6. Try it

1. `make migrate` (or `make seed`), then `make run`. The log says `google wallet: enabled`.
2. Open the join page, for example with `npm run phone` in `barber-app/`:
   `https://<your-computer>:4173/j/salon-el-houma`, on the Android phone.
3. Register. On the card page, tap the Google Wallet button and save the card.
4. Scan the card with the barber app and add a stamp. The card in Wallet updates.

If the page says Google Wallet is not working, the backend log has the error from Google. The usual cause is step 3.

## Shop location (nearby notification)

The phone can show the card when the client walks past. Pass `-at` to
`make add-shop` (right-click the shop in Google Maps to copy its position). For an existing shop:

```sql
UPDATE shops SET latitude = 36.8065, longitude = 10.1815 WHERE slug = 'salon-el-houma';
```

Cards pick it up when they are created and at their next stamp. Google only notifies users who allowed
Wallet notifications and "always" precise location, and Google decides the distance and the wording.

## 7. Going live (later)

1. Replace the plain button on the card page with the official
   [Add to Google Wallet button](https://developers.google.com/wallet/retail/loyalty-cards/web) artwork.
2. In the console, complete **Business Profile** (business details and a payments profile).
3. Open **Google Wallet API** and click **Request publishing access**.

After approval anyone can save a card and **[TEST ONLY]** disappears.
