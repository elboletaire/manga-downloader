---
name: altstore-pal
description: Use when submitting the iOS app to Apple for AltStore PAL or working on it - the AltStore PAL workflow (altstore-pal.yaml), its state line in the release notes, the issue it opens when it needs the owner, holds and secrets, tools/pal, the store-signed build and scripts/ios-pal.sh, App Store Connect and its record, notarization, a reviewer's question or rejection, attaching Apple's package (ADP) to a release, the PAL source (altstore-pal.json), or the App Store Connect screenshots.
---

# AltStore PAL

[AltStore PAL](https://altstore.io) installs only builds Apple has notarized,
in the EU, Japan and Brazil. The iOS app shipped with `v30.0.0` for AltStore
Classic and SideStore, which use the ad-hoc IPA; PAL comes after it. For PAL a
release is uploaded to App Store Connect, reviewed by Apple, and its notarized
package (the ADP) is attached to the GitHub release. The `AltStore PAL`
workflow does that for each release (Checklist B). Nothing here changes
Classic or SideStore.

A release is never held back for PAL. It is published as always, and PAL gets
it when Apple accepts it.

The one-time setup in App Store Connect (Checklist A) was done on 24 December
2026. The texts and answers typed into App Store Connect are in two files the
maintainer keeps outside the repository: `listing.md`, for the app record, and
`review-notes.md`, for Apple's reviewer. Never commit them.

| Path | What |
|---|---|
| `.github/workflows/altstore-pal.yaml` | The workflow: upload, prepare, submit, attach, website. |
| `tools/pal/` | Its Go tool, which reads App Store Connect, keeps the state line in the release's notes and opens the issue that reaches the owner. |
| `scripts/ios-pal.sh` | Builds or re-signs, checks and uploads the IPA, then fetches and attaches the ADP. |
| `assets/altstore-pal/iphone/`, `assets/altstore-pal/ipad/` | Four screenshots each. |

Rules for this skill and everything typed into App Store Connect:

- **Uploads are automatic. Submission is automatic only while the owner keeps
  `PAL_AUTO_SUBMIT` on.** An agent never changes that variable on its own, and
  never submits a version or uploads one by hand without the owner's go-ahead,
  given after seeing what is sent.
- **Say what the app does.** The description and the review notes describe it
  completely and as it is. If a reviewer asks a question, answer it the same
  way. Never resubmit with a changed account of what the app does.
- **Nothing personal in the repository.** No legal name, email, phone, device
  ID, Developer ID, token, key or signing identity goes into a file of the repository. They
  stay in App Store Connect and in the shell's environment.

The steps were read in Apple's and AltStore's documentation on 23 December
2026; the links are next to each one. The few marked *(unverified)* name
something that documentation doesn't show.

## Decided

- The developer shown to users is the account's legal name.
- Every supported site stays in the iOS build. Only the sites that need a
  desktop browser are refused, as the app already does.
- The age rating is 18+, by override.
- The name is "Manga Downloader", or "Manga Downloader: CBZ & EPUB" if that
  one is taken.
- The Ko-fi link stays in the iOS build and is declared in the review notes.
- No release waits for PAL.
- There's no listing on explore.alt.store for now: it's permanent.

## Checklist A: once

Done on 24 December 2026, the developer portal first, then App Store Connect
from top to bottom. It is kept for the yearly renewal (step 3) and for doing
it again. Nothing here needs a build of the app, and the two text files are
at hand throughout.

### In the developer portal

Open <https://developer.apple.com/account> as the Account Holder.

**1. The agreement.** If the page asks you to review the Apple Developer
Program License Agreement, read and accept it *(unverified: the wording of
that prompt)*. Its Attachment 14 holds the EU terms, and accepting it is what
turns on the alternative distribution tools in App Store Connect
([Apple](https://developer.apple.com/support/apps-in-the-eu/)).

**2. Two App IDs**
([Register an App ID](https://developer.apple.com/help/account/identifiers/register-an-app-id/)).
Open <https://developer.apple.com/account/resources> and do this twice:

1. Click **Identifiers** in the sidebar, then the add button (**+**).
2. Select **App IDs**, click **Continue**. Keep the type that is already
   selected, click **Continue**.
3. **Description**: `Manga Downloader`, then `Manga Downloader Share` the second time.
4. Select **Explicit App ID**. **Bundle ID**:
   `com.github.elboletaire.mangadownloader`, then
   `com.github.elboletaire.mangadownloader.share` the second time.
5. Tick no capability. Click **Continue**, then **Register**.

**3. The certificate and two profiles.** A team is allowed one distribution
certificate of each type, created by the Account Holder or an Admin
([Certificates overview](https://developer.apple.com/help/account/certificates/certificates-overview)).
Reuse the Apple Distribution one if the Mac already has it:

```sh
security find-identity -v -p codesigning | grep "Apple Distribution"
```

If that prints a line, keep its 40-character hash: it is `IOS_DIST_IDENTITY`.
If it prints nothing, make one:

1. In Keychain Access, choose **Keychain Access > Certificate Assistant >
   Request a Certificate from a Certificate Authority**. Enter your email and
   a name, leave **CA Email Address** empty, choose **Saved to disk**, click
   **Continue**
   ([Apple](https://developer.apple.com/help/account/certificates/create-a-certificate-signing-request)).
2. In the portal, click **Certificates** in the sidebar, then the add button
   (**+**).
3. Under **Software**, select **Apple Distribution**, click **Continue**
   *(unverified: Apple documents these three steps for other certificate
   types only)*.
4. Click **Choose File**, pick the `.certSigningRequest`, click **Continue**,
   then **Download**.
5. Double-click the `.cer`, then run the `security` command again.

The Developer ID Application certificate the macOS releases use can't sign an
iOS upload.

Then the profiles
([Create an App Store Connect provisioning profile](https://developer.apple.com/help/account/provisioning-profiles/create-an-app-store-provisioning-profile)),
twice, once per App ID:

1. Click **Profiles** in the sidebar, then the add button (**+**).
2. Under **Distribution**, select **App Store Connect**, click **Continue**.
3. Choose the App ID in the **App ID** menu, click **Continue**.
4. Select the Apple Distribution certificate, click **Continue**.
5. Name it `Manga Downloader Store`, then `Manga Downloader Share Store`. Click
   **Generate**, then **Download**.

Keep both `.mobileprovision` files in a folder outside the repository.

### In App Store Connect

Open <https://appstoreconnect.apple.com>.

**4. Business.** Click **Business**. On the **Agreements** tab, check that no
agreement waits for a signature: an app can't be added until the Account
Holder has signed the latest one
([Add a new app](https://developer.apple.com/help/app-store-connect/create-an-app-record/add-a-new-app)).
Then, on the same tab, the trader status
([Apple's steps](https://developer.apple.com/help/app-store-connect/manage-compliance-information/manage-european-union-digital-services-act-trader-requirements)):

1. Scroll down to **Compliance**. Next to **Digital Services Act**, click
   **Complete Compliance Requirements**. If the status is already declared for
   the account, there is nothing to do here.
2. Choose "This is a trader account." or "This is not a trader account." The
   choice is yours: `listing.md` says what it depends on. A trader enters an
   address, a phone number and an email, verifies them, and Apple displays
   them.

**5. A key for uploads.** `scripts/ios-pal.sh upload` needs an App Store
Connect API key with the Developer role or higher. The team key the macOS
notarization uses works if its role allows it. The workflow's key needs more:
see "The workflow's setup". To look, or to make one: click
**Users and Access**, the **Integrations** tab, **App Store Connect API**,
**Team Keys** *(unverified: Apple's page for these names would not load;
they are from memory)*. The key file is named `AuthKey_<key id>.p8` and can be
downloaded once; put it in `~/.appstoreconnect/private_keys/`. The Key ID and
the Issuer ID are on that page.

Skip this step to upload with the Transporter app instead, signed in with your
Apple ID
([Upload builds](https://developer.apple.com/help/app-store-connect/manage-builds/upload-builds)).

**6. The app record**
([Add a new app](https://developer.apple.com/help/app-store-connect/create-an-app-record/add-a-new-app)).

1. In **Apps**, click the add button (**+**), then **New App**.
2. **Platforms**: iOS. **Name**: `Manga Downloader`. If App Store Connect says
   the name is in use, type `Manga Downloader: CBZ & EPUB`.
3. **Primary Language**: English (U.S.). **Bundle ID**:
   `com.github.elboletaire.mangadownloader`. **SKU**: `manga-downloader`.
4. **User Access**: Full Access. Click **Create**.

**7. Fill the record.** The texts are in `listing.md`, the notes in
`review-notes.md`, the images in `assets/altstore-pal/`. Stay in the app and go down
its sidebar:

1. **App Information** (under **General**): copy the **Apple ID**, a number,
   into your notes: it becomes the source's `marketplaceID` and is public.
   Enter the subtitle and the categories.
2. On the same page, below **Age Ratings**, click **Set Up Age Ratings** and
   answer as `listing.md` says: 18+, by override
   ([Set an app age rating](https://developer.apple.com/help/app-store-connect/manage-app-information/set-an-app-age-rating)).
3. **Content Rights**, on the same page: leave it unanswered. Notarization
   doesn't require it. If App Store Connect insists, see "Content Rights" in
   `listing.md`.
4. **App Privacy**
   ([Manage app privacy](https://developer.apple.com/help/app-store-connect/manage-app-information/manage-app-privacy)):
   next to **Privacy Policy** click **Edit**, enter
   `https://mangadownloader.cat/en/privacy/`, click **Save**. Then the data
   answer. For an app that makes the update check it is: "Yes, we collect data
   from this app", **Usage Data** > **Product Interaction**, used for
   **Analytics**, not linked to the user's identity, not used for tracking;
   then **Publish** on the top right *(unverified: the labels of these
   screens)*. As of 26 December 2026 the published answer is still "No, we do
   not collect data from this app", which was true up to 30.0.1, whose app
   makes no check. It has to change before the first release with the check is
   published: see "Before the first release with the update check".
5. The version the record starts with, under **iOS App**: drop the four files of
   `assets/altstore-pal/iphone/` on the "iPhone with Dynamic Island (medium display)"
   row and the four of `assets/altstore-pal/ipad/` on the iPad 13" row, and paste the
   description, the keywords, the support URL and the marketing URL. Leave the
   version number for the first submission.
6. **App Review Information**, further down: untick **Sign-in required**; enter
   your own contact name, phone (with `+` and the country code) and email;
   paste `review-notes.md`'s text in **Notes**. Click **Save** on the top right.

What notarization requires is on
[Submit for Notarization](https://developer.apple.com/help/app-store-connect/managing-alternative-distribution/submit-for-notarization):
name, rating, bundle ID, SKU, primary language, primary category, screenshots,
description, support URL, version number, App Review information and privacy
policy URL.

**8. Link the account to AltStore**
([Apple's steps](https://developer.apple.com/help/app-store-connect/managing-alternative-distribution/manage-distribution-on-an-alternative-app-marketplace),
[AltStore's](https://faq.altstore.io/developers/distribute-with-altstore-pal)).
It comes last because it needs the app, and it has to be done before the app
is submitted.

1. On the top right, click your name, then **Edit Profile**. Under the team
   name, find the **Developer ID** and click **Copy**. It is a UUID, not the
   team ID.
2. Register it with AltStore
   ([REST API](https://faq.altstore.io/developers/rest-api)), with your own email:

   ```sh
   curl -H 'Content-Type: application/json' -X POST \
     --data '{"developerID":"<Developer ID>","email":"<your email>"}' \
     https://api.altstore.io/register
   ```

   The answer has a `token` and its `expiration`. Use the token before then.
3. In **Users and Access**, under **Integrations**, click **Marketplace**.
4. Click the add button (**+**), or **Add Marketplace** the first time.
5. Paste the token, click **Next**.
6. Select Manga Downloader, click **Next**.
7. Choose to have Apple notify the marketplace (AltStore's page calls the
   option "Yes, send notifications"), click **Add**. AltStore then processes
   each notarized package by itself.
8. Back on the version's page, at the end of **App Review Information**, click
   **Edit** under **Review Type**, select **Notarization**, click **Save**. The
   option only shows once a marketplace is linked.

### What you end with

Keep these, outside the repository:

- the certificate's hash (`IOS_DIST_IDENTITY`) and the two profiles' paths;
- the Key ID and the Issuer ID, or the choice of Transporter;
- the name that was accepted and the app's Apple ID. The Apple ID is the only
  one of these that goes anywhere public, and nothing has to be done with it:
  the source reads it from Apple's package.

A different trader status for this app alone can be set at any time: **Apps**,
the app, **App Compliance** under **General**, **Edit** under **Digital
Services Act**.

## The first submission

v30.0.1 is the first version. It was uploaded and submitted by hand, and is
with Apple. The workflow leaves it alone and starts with the release after
it, so when Apple accepts it, finish with "By hand", steps 3 to 5.

1. To try the first package from a temporary public repository before the
   real release, such as `md-pal-staging`, get the package ID ("By hand",
   step 3) and:

   ```sh
   scripts/ios-pal.sh fetch <ADP ID> /tmp/adp
   gh release create vX.Y.Z -R <you>/md-pal-staging --notes rehearsal
   scripts/ios-pal.sh attach vX.Y.Z /tmp/adp --repo <you>/md-pal-staging
   PAL_SOURCE_REPO=<you>/md-pal-staging pnpm --dir website build
   ```

   Commit `website/dist/altstore-pal.json` to the staging repository. On the
   iPhone, copy the Documents folder of any installed development build out
   first, then add the file's `raw.githubusercontent.com` URL as a source in
   AltStore PAL (2.2 or later) and install. If it works, attach the same
   package to the real release and run `Website` ("By hand", steps 4 and 5),
   and delete the staging repository.
2. Download one chapter, and share a link from Safari to the app.
3. Write down, in this skill: how long the review took, the state the accepted
   version ended in, the files the ADP really holds and its manifest's fields,
   whether a development build or a Classic install had to be deleted first,
   and whether PAL asked for anything the source lacked. Then update "Not
   verified yet".

Only then does the wording that says PAL can't install the app change, in the
README, `docs/app.md` and the website.

## Before the first release with the update check

Up to 30.0.1 the iOS app doesn't make the update check, and App Privacy says
"data not collected". A later release's app makes the check when `shouldCheckUpdates`
(`gui/update.go`), at the release's tag, no longer ends in `!isMobile()`:
version 31 as planned. The check is on by default, in AltStore PAL's copy too,
and each one is counted (the privacy policy says how). Apple calls that
collecting data, so the old answer is untrue for that release.

`PAL_AUTO_SUBMIT` sends a published release to Apple by itself, within the
hour, with whatever App Privacy says then. So before that release is
published:

1. **Tell the owner**, without being asked, that App Privacy must change
   first, and to what (Checklist A, step 7.4). Only the owner can change it.
2. The owner also adds the check and its Settings switch to `review-notes.md`
   and to the release's What's New: Apple wants new features named in the
   notes.
3. **Wait for the owner to confirm** that the new answer is published in App
   Store Connect. Until then don't publish the release, and don't help to: no
   `gh release create`, no draft made public.

The answer covers the whole app, not one version, so it changes only after
Apple has accepted 30.0.1. If 30.0.1 is still with Apple when the release is
ready, raise that too: the owner decides what waits.

Until that release is out, a 30.0.x build or release comes from the `v30.0.1`
tag (a branch off it for a fix), never from `master`, whose app may already
make the check.

Once the answer is published, write the date here.

## Checklist B: each release

Publish the release as always. That is all: the `AltStore PAL` workflow
(`.github/workflows/altstore-pal.yaml`) does the rest, and nothing in the
release waits for it or fails because of it. With `PAL_AUTO_SUBMIT` on and
nothing going wrong, it opens no issue and notifies nobody. The one exception
is the first release with the update check: see the section above before
publishing it.

The workflow runs from `master` when `Release mobile` ends, every hour, and by
hand. A run takes the newest published release after v30.0.1 (never a draft
or a pre-release), moves it as far as it can and ends; none waits for Apple.

1. **Upload**, on a GitHub-hosted Mac: the release's
   `manga-downloader-ios-vX.Y.Z.ipa`, once its build attestation verifies,
   re-signed with the store certificate and profiles, and checked. Nothing is
   rebuilt, and a build Apple already lists isn't uploaded again.
2. **Prepare**, once Apple has processed the build: version X.Y.Z (created, or
   an older version that is still editable and in no submission, renamed) as
   a Notarization with a manual release, with the build it uploaded (or a
   higher one uploaded by hand) and What's New. It reads the version back
   before going on.
3. **Submit**, when the repository variable `PAL_AUTO_SUBMIT` is `true`.
   Otherwise it opens an issue saying the version is ready, and closes it
   once you have submitted.
4. **Attach**, once Apple has accepted the version and made its package: the
   pass fetches it through AltStore and attaches it to the release.
5. **Website**: it runs the `Website` workflow on `master`, so the PAL source
   lists the version. The release is then finished.

A newer release replaces the ones before it: PAL can skip versions, so the
next run takes only the newest and closes an older release's issue. While an
older version is in Apple's review the newer one waits, and nothing is
cancelled for you.

### The state line

The workflow keeps where a release is in one hidden line of the release's
notes, `<!-- pal-state: {"tag":"vX.Y.Z",…} -->`: the steps finished (`upload`,
`attach`, `website`), the build sent, a hold, and what the owner was already
told. GitHub doesn't show it, and it reaches neither Apple nor the AltStore
sources.

Leave the line alone when editing the notes. Without it the workflow starts
over: nothing is uploaded twice, as it asks Apple first, but a message can
repeat. A line copied from another release's notes is ignored and replaced. A
line that can't be read (not JSON, or two for the same release) stops the
release, with a warning in the run, until the notes are fixed.

The notes are edited and the assets added on a release that is already
published, so GitHub's immutable releases must stay off for the repository, as
they are.

### When an issue asks

When the workflow needs a person it opens the issue "Release vX.Y.Z: AltStore
PAL", assigned to the owner. Each reason is told once: the first opens the
issue, the next ones are comments. The pass that needs nothing any more closes
it, and a new reason reopens it.

- **"X.Y.Z is ready in App Store Connect"**: `PAL_AUTO_SUBMIT` isn't `true`.
  In **Apps**, select the app and the version, look it over, click **Add for
  Review**, then **Submit to App Review**
  ([Submit for Notarization](https://developer.apple.com/help/app-store-connect/managing-alternative-distribution/submit-for-notarization)).
  The next pass sees it and goes on. Setting the variable instead
  (`gh variable set PAL_AUTO_SUBMIT --body true`) submits it at the next pass,
  and every release after it.
- **"App Store Connect rejected X.Y.Z, or its submission has an open
  message"**: see "A rejection". The API carries no text from Apple, and a
  question asked during the review doesn't show in it at all: Apple emails
  it. The pass keeps watching, and picks up a version resubmitted by hand.
- **X.Y.Z waits for an older version, which has an open message**: answer it,
  see "A rejection".
- **Apple accepted X.Y.Z but there is no package**: after a day, check that
  the marketplace is linked (Checklist A). The pass keeps looking.
- **A hold**: see below.

### A hold

A hold stops the automatic runs for that release, so a failure isn't retried
every hour. The issue names the reason: the upload job failed or was
cancelled, Apple couldn't process the build, never listed it or it expired,
App Store Connect refused the key (its role, or a revoked key), an open review
submission holds something else, the version didn't read back as prepared or
is in a state the pass doesn't handle, the package couldn't be fetched or
attached, or GitHub or Apple refused a request. Rate limits, server errors and
network failures don't hold: the next pass retries.

Fix the cause, then run the workflow by hand, which clears the hold:

```sh
gh workflow run altstore-pal.yaml -f tag=vX.Y.Z
```

The same failure holds and tells you again.

To stop a release yourself, hold it. Nothing runs for it until the next run
by hand without `stop`, and closing its issue stops nothing:

```sh
gh workflow run altstore-pal.yaml -f tag=vX.Y.Z -f stop=true
```

### Running it by hand

`gh workflow run altstore-pal.yaml`, or **Run workflow** on the `AltStore PAL`
page, from `master`: the environment refuses any other branch.

| Input | What it does |
|---|---|
| `tag` | A release tag. Empty is the newest release. |
| `build` | Uploads the release's IPA again under this build number, even when its upload is recorded: for a build Apple couldn't process. It takes up to three numbers and must be higher than the last, so `30.1.1` is the second build of `30.1.0`. |
| `stop` | Holds the release instead of running anything ("A hold"). |
| `dry_run` | Re-signs and checks the IPA and reads App Store Connect, but uploads nothing, writes nothing to Apple or GitHub, fetches no package, and neither clears nor sets a hold. The log has a `would:` line per write. |

Only a run that names its tag takes an older release, v30.0.1 and the ones
before it included, and it makes one pass: the hourly runs don't go on with
it. A pre-release runs nothing, and an unknown tag fails the run.

Apple can take minutes to list a new build. The passes wait for that exact one
and never fall back to an older one; after 24 hours without it they hold.

### What's New

The pass takes the text from the release notes. Put a block in them to choose
it:

```markdown
<!-- whats-new
Fixes for three sites, and faster downloads.
-->
```

GitHub doesn't show the block. Without one, the notes are used as plain text
(the Markdown, the pull request numbers and the changelog link dropped), cut
at 4000 characters; empty notes give "Bug fixes and improvements." The same
text goes to every language of the version, and the block is the way to keep
something in the notes out of App Store Connect.

### By hand

Each step can be done without the workflow, on the owner's Mac, with the
variables of `scripts/ios-pal.sh` below. Show the owner what is sent, and wait
for their go-ahead before uploading or submitting.

1. Build at the tag and upload (or drop the IPA on Transporter):

   ```sh
   git checkout vX.Y.Z
   scripts/ios-pal.sh build X.Y.Z
   scripts/ios-pal.sh upload gui/build/bin/ios/manga-downloader-store-X.Y.Z.ipa
   ```

2. Submit it
   ([Submit for Notarization](https://developer.apple.com/help/app-store-connect/managing-alternative-distribution/submit-for-notarization)).
   In **Apps**, select the app, click the add button (**+**) next to **iOS
   App**, enter X.Y.Z and click **Create**
   ([Create a new version](https://developer.apple.com/help/app-store-connect/update-your-app/create-a-new-version)).
   Fill **What's New in this Version** and select the build. Under **App
   Review Information**, click **Edit** under **Review Type**, select
   **Notarization**, click **Save**: this is set per version. Click **Add for
   Review**, then **Submit to App Review**.
3. When the version is accepted, get the package ID
   ([Apple's steps](https://developer.apple.com/help/app-store-connect/managing-alternative-distribution/get-an-alternative-distribution-package-id)):
   in **Apps**, select the app, click **History**, find **Alternative
   Distribution Package ID** next to the version, click **Copy**.
4. Fetch the package and attach it to the published release:

   ```sh
   scripts/ios-pal.sh fetch <ADP ID> /tmp/adp
   scripts/ios-pal.sh attach vX.Y.Z /tmp/adp
   ```

5. Run the `Website` workflow from `master`, or wait for the daily deploy
   (05:17 UTC). Until then PAL users stay on the version before.

A release the workflow handles needs nothing after a step done by hand: its
next pass reads Apple's state, attaches only what is missing, runs `Website`
and finishes.

### When the website build fails

The website build fails, and deploys nothing, when a published release's
`manifest.json` can't be fetched or read, or when two releases' manifests name
different `appleItemId`s. That stops the whole site, the Classic and SideStore
source included, which stay as last deployed. The failed `Website` run names
the release: delete the PAL assets from it (`gh release delete-asset vX.Y.Z
manifest.json`, then `signature` and the `.ipa` files), run the workflow
again, and attach the package again once it is right. A package that is only
incomplete is left out of the PAL source with a warning.

## The workflow's setup

Done by the owner on 24 December 2026, from a terminal in the repository, with
an App Store Connect key of PAL's own. The commands stay for the yearly
renewal. Nothing here prints a secret, and an agent never reads the files it
names.

The secrets live in an environment, `altstore-pal`, that only `master` can
use. The workflow's three triggers all run it from `master`, which takes only
signed commits through pull requests, so a pull request never reaches them.
Run every command even when the environment already exists: GitHub creates it,
open to any branch and without secrets, when a release runs the workflow
before this setup.

```sh
gh api -X PUT repos/elboletaire/manga-downloader/environments/altstore-pal --input - <<'J'
{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}
J
gh api -X POST repos/elboletaire/manga-downloader/environments/altstore-pal/deployment-branch-policies \
  -f name=master -f type=branch
# Keychain Access > My Certificates > the Apple Distribution identity > Export, with a new password
base64 -i ~/dist.p12 | gh secret set IOS_DIST_CERT_P12 --env altstore-pal
gh secret set IOS_DIST_CERT_PASSWORD --env altstore-pal   # asks for the password
base64 -i <Manga Downloader Store profile> | gh secret set IOS_PROFILE --env altstore-pal
base64 -i <Manga Downloader Share Store profile> | gh secret set IOS_SHARE_PROFILE --env altstore-pal
rm -P ~/dist.p12
# with a key of PAL's own:
gh secret set ASC_KEY_P8 --env altstore-pal < ~/.appstoreconnect/private_keys/AuthKey_<key id>.p8
gh secret set ASC_KEY_ID --env altstore-pal               # asks for the Key ID
```

| Secret | What | Job |
|---|---|---|
| `IOS_DIST_CERT_P12` | base64 of a `.p12` with the Apple Distribution identity and nothing else: not the Developer ID one | upload |
| `IOS_DIST_CERT_PASSWORD` | the `.p12`'s password | upload |
| `IOS_PROFILE`, `IOS_SHARE_PROFILE` | base64 of the two store profiles of Checklist A | upload |
| `ASC_KEY_P8`, `ASC_KEY_ID`, `ASC_ISSUER_ID` | the App Store Connect API key | upload, reconcile |

The key needs the App Manager role, or Admin: a Developer key can upload, but
not create a version, submit it or read the package ID. A key is for the whole
team, not for one app, so give PAL a key of its own in the environment rather
than raising the role of the repository's key, which the macOS notarization
uses. An environment secret replaces the repository secret of the same name in
this environment's jobs only; `ASC_ISSUER_ID` is the team's, so the
repository's serves.

`PAL_AUTO_SUBMIT` is a repository variable, `true` since 24 December 2026 at
the owner's request. Only the exact value `true` submits, and only the owner
changes it. Each pass reads it, so it can change midway: turned on, the next
pass submits a version that is ready and closes its issue; turned off before
the submission, the next pass stops at ready and opens the issue. Once a
version is with Apple it changes nothing.

**Each year** the certificate and both profiles expire. Renew them (Checklist
A, step 3) and set the first four secrets again. The upload job prints each
profile's expiry date, warns from 30 days before it, and fails on an expired
one. An expired certificate fails it too, as no valid identity. Either way the
failure holds the release and opens its issue.

## `scripts/ios-pal.sh`

It runs on the owner's Mac, and in the workflow's upload and reconcile jobs.
It reads its secrets from the environment and never prints a key.

| Command | What it does |
|---|---|
| `build <version> [build]` | Runs `make package/gui/ios` with the store identity and profiles and `IOS_DISTRIBUTION=pal`, which sets `MDDistribution` to `pal` in the app's `Info.plist` before it is signed, copies the IPA to `gui/build/bin/ios/manga-downloader-store-<version>.ipa`, and runs `check` on it. Needs `IOS_DIST_IDENTITY`, `IOS_PROFILE` and `IOS_SHARE_PROFILE`. `[build]` is the build number, the version when left out. |
| `resign <ipa> <version> [build]` | Makes the same store IPA from the release's ad-hoc one without building: it refuses an archive with a symbolic link, more than one app or another version, sets `[build]` in the app and its extensions when given, sets `MDDistribution` to `pal` in the app's `Info.plist`, signs with the variables of `build` (and `IOS_KEYCHAIN` when set) and runs `check`. |
| `check <ipa> [version] [build]` | Checks the IPA without the network and prints one line per problem: the signature, the signing certificate (Apple Distribution), the entitlements and the embedded profile of the app and of the Share extension, the version and build in both, the app's `MDDistribution` (`pal`), the SDK, the icons, the privacy manifest and the architecture. |
| `upload <ipa>` | Runs `xcrun altool --validate-app`, then `--upload-app`. Needs `ASC_KEY_ID` and `ASC_ISSUER_ID`, and `ASC_KEY_PATH` when the key isn't in `~/.appstoreconnect/private_keys/`. |
| `fetch <adp-id> <dir>` | Asks AltStore to process the package, waits for its download link (it asks every 30 seconds, for 20 minutes at most), and unpacks it into the empty `<dir>`. A package that fails a check leaves `<dir>` as it was, so the same command can be run again. Prints the manifest's `bundleId`, `shortVersionString`, `bundleVersion` and `appleItemId`, and fails when the package isn't this app's. |
| `fetch --zip <file> <dir>` | The same checks on a package already downloaded. |
| `attach <tag> <dir> [--repo owner/name]` | Uploads `manifest.json`, `signature` and every `.ipa` of `<dir>` to the release, under their own names. Fails when the tag isn't `v` plus the manifest's version, and never replaces an asset that is already there. |
| `ci-setup` | CI only. Imports the certificate into a throwaway keychain, writes the profiles and the key under `$RUNNER_TEMP`, and puts their paths in `$GITHUB_ENV` for `resign` and `upload`. A missing secret is named, never printed. |
| `ci-cleanup` | CI only. Deletes what `ci-setup` made and restores the keychain search list, also after a setup that failed half way. |

`MDDistribution` is how the app knows it is AltStore PAL's copy; the release
IPA, which AltStore Classic and SideStore install, has no such key. A marked
copy's update check reports a release only once Apple's package is attached to
it, so a PAL user is never told of a version PAL can't install yet (the gui
skill, "Update check on phones"). A store IPA without the marker would tell
them too early, which is why `check` refuses it.

The package's files must reach the release byte for byte: AltStore refuses a
package whose files changed, a reformatted `manifest.json` included
([Distribute with AltStore PAL](https://faq.altstore.io/developers/distribute-with-altstore-pal)).
`fetch` and `attach` rewrite nothing.

## `tools/pal`

The workflow's Go tool (`go run ./tools/pal <command>`, standard library
only). It reads `GITHUB_TOKEN` and `GITHUB_REPOSITORY`, and for App Store
Connect `ASC_KEY_ID`, `ASC_ISSUER_ID` and `ASC_KEY_PATH`. Every command takes
`-dry-run`, which sends no write. `go test ./tools/pal/...` runs it against
local fakes of both APIs, without the network.

| Command | What it does |
|---|---|
| `plan [-tag vX.Y.Z] [-force] [-stop]` | GitHub only. Finds the release, closes the issues of the releases it replaces, and says whether the upload and the reconcile jobs are needed. `-force` clears a hold, and `-stop` sets one without telling anyone. |
| `uploaded -tag vX.Y.Z [-build N] [-mark]` | Says whether Apple lists a build of the version; `-mark` records the upload when it does. |
| `uploaded -tag vX.Y.Z -sent [-build N]` | Records the upload without asking Apple, after an upload, and the build for the passes to wait for. |
| `hold -tag vX.Y.Z -reason TEXT` | Sets a hold and tells the owner once. |
| `reconcile -tag vX.Y.Z [-submit]` | One pass over the release, steps 2 to 5 of Checklist B. Only `-submit` lets it send a version to review. |

It exits 0 when a pass finished, waited or hit an error the next pass retries,
1 on anything else, and 2 on bad flags.

## Guards

These keep a mistake, or a compromised dependency, from releasing or leaking
anything. Don't weaken one to get a run through; a change to any of them is
the owner's decision.

- **Submission**: the workflow passes `-submit` only when `PAL_AUTO_SUBMIT` is
  exactly `true`. One function sends the submission (`Submit` in
  `tools/pal/internal/asc`), after reading the version again: it refuses
  unless the review type is Notarization and the submission holds that version
  and nothing else.
- **No App Store release**: the client sends only the requests of its
  allowlist (`allowed`), which has no release, pricing, availability or delete
  call, and follows no redirect. Every version it creates or updates is a
  Notarization with a manual release.
- **Dry run** refuses every method but `GET`, on App Store Connect and on
  GitHub.
- **The IPA**: only one whose attestation says `release-mobile.yaml` built it,
  at the release's tag or on `master`, on a GitHub-hosted runner, is signed.
  It is signed and uploaded, never run.
- **The secrets** reach only steps of the two jobs in the `altstore-pal`
  environment, through `env`. The upload job's runner label is written in the
  workflow, not read from `MACOS_RUNNER`, so it never lands on a self-hosted
  Mac. The workflow has no `pull_request` trigger and doesn't run in a fork.
- **Public logs and issues**: the client asks only for the fields it uses
  (never who submitted or their email), never prints a reply, and a comment
  carries nothing from Apple but an error's code and detail.
- **The release notes and the issue**: only the `pal-state` line of the notes
  is edited, the owner is told once per reason, and an issue is opened only
  when a person is needed. The plan and upload jobs hold `contents: write` for
  that line alone, and no job leaves its token in the checkout.

## Not verified yet

As of 24 December 2026 the workflow hasn't run for a release: v30.0.1 went by
hand. Check these on the first runs, and write what happened here:

- That the environment's API key has the role the passes need.
- The state a Notarization-only version ends in once accepted. Apple doesn't
  document it, so the pass goes by the package existing.
- That `altool` on `macos-26-intel` uploads an IPA built with Xcode 27. If it
  doesn't, the upload job moves to the `xcode-27` label.
- That the exported `.p12` gives a valid identity on a hosted runner.
  `ci-setup` imports Apple's WWDR intermediates (G3 and G6) when it doesn't.
- That the re-signed IPA is what `build` makes, and that Apple takes it.
- Whether Apple takes What's New on a first version through the API (the pass
  skips a refusal), and whether naming other platforms in it matters to the
  reviewer: the `whats-new` block is the way around it.
- AltStore's API: its page documents neither its `status` values nor a limit.
- That App Store Connect's upload checks take an IPA whose `Info.plist` has
  the `MDDistribution` key. Custom keys are common, but no build with it was
  uploaded as of 26 December 2026.
- How the reviewer takes an update check that is on by default and counted
  without asking (guideline 5.1.1(ii) allows legitimate interest under the
  GDPR). If they object, the release is unaffected and PAL stays on the last
  accepted version; what to change is the owner's decision.

## A rejection

A rejection of one version is routine and touches nothing else in the account.

1. Read the reviewer's message and answer it
   ([Reply to App Review messages](https://developer.apple.com/help/app-store-connect/manage-submissions-to-app-review/reply-to-app-review-messages)):
   in **Apps**, select the app, click the link at the top that says there are
   unresolved issues, click **Resolve** next to the submission, then **Reply
   to App Review**. Answer what was asked, as it is. If the question is about
   what the app reads, the answer is in `review-notes.md`.
2. If the app needs a fix, the workflow can't carry it: it only re-signs the
   release's IPA. Fix it on a branch off the release's tag (`v30.0.1` for a
   30.0.x fix, never `master`: see "Before the first release with the update
   check"), then build the same version by hand with a higher build number and
   upload it ("By hand", step 1):

   ```sh
   scripts/ios-pal.sh build X.Y.Z X.Y.<Z+1>
   ```

   Or publish the fix as a new release. Its pass waits while the rejected
   submission has an open message, and says so in its issue, then gives the
   rejected version the new number, once it is in no submission.
3. If only the texts need a change, edit them: the same build can go back.
   Bring `listing.md` and `review-notes.md` in step.
4. Select the new build in the version, if there is one, and submit again by
   hand. The pass never prepares or submits a rejected version, with
   `PAL_AUTO_SUBMIT` or without it; it sees the resubmission and goes on.
5. Don't resubmit with a different account of what the app does. If the
   reviewer's objection is to what the app is, stop and decide with that text
   in hand.

Meanwhile nothing changes for anyone: the release is out, and PAL users stay
on the last version Apple accepted.

## The screenshots

Four per device, in the order they're shown: the start screen, a series'
chapters, a download running, and the saved files.

| Folder | Size | App Store Connect row |
|---|---|---|
| `assets/altstore-pal/iphone/` | 1206 × 2622 | iPhone with Dynamic Island (medium display) |
| `assets/altstore-pal/ipad/` | 2048 × 2732 | iPad 13" |

Both sizes are in Apple's
[screenshot specifications](https://developer.apple.com/help/app-store-connect/reference/screenshot-specifications),
and each row takes up to ten. The medium display is the iPhone row App Store
Connect asks for; it refuses the large display's 1290 × 2796 there.

They come from the frontend's mock (`?mock&platform=ios&shot&nohistory`) at
`v30.0.0`, in a headless browser, at 430 × 932 at 3x (then scaled to the
row's size) and 1024 × 1366 at 2x, with no status bar. The mock's own data is a real series, and its URL history
lists real ones, so the history was left empty and the browser swapped the
series for an invented one as the page loaded: "The Cartographer of Lost
Harbours" on `example.com`, with invented chapter titles. No real series,
cover, site or page appears in them. Retake them when the screens change.

There is no shot of the Options panel: in `v30.0.0` the URL box showed through
its header.
