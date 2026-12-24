package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// bundleID is the app's bundle ID, as scripts/ios-pal.sh has it.
const bundleID = "com.github.elboletaire.mangadownloader"

// websiteWorkflow is dispatched on master once the package is attached.
const websiteWorkflow = "pages.yaml"

// retryStatus is the status of a pass that ended on a transient error.
const retryStatus = "waiting for Apple or GitHub, the next pass retries"

// sentLimit is how long Apple may take to list a build after its upload.
const sentLimit = 24 * time.Hour

// packageLimit is how long an accepted version may wait for its package.
const packageLimit = 24 * time.Hour

// Version (appVersionState) and submission states the pass reads.
const (
	stPrepare                   = "PREPARE_FOR_SUBMISSION"
	stReadyForReview            = "READY_FOR_REVIEW"
	stWaiting                   = "WAITING_FOR_REVIEW"
	stInReview                  = "IN_REVIEW"
	stUnresolved                = "UNRESOLVED_ISSUES"
	stRejected                  = "REJECTED"
	stMetadataRejected          = "METADATA_REJECTED"
	stInvalidBinary             = "INVALID_BINARY"
	stDeveloperRejected         = "DEVELOPER_REJECTED"
	stAccepted                  = "ACCEPTED"
	stReadyForDistribution      = "READY_FOR_DISTRIBUTION"
	stProcessingForDistribution = "PROCESSING_FOR_DISTRIBUTION"
	stPendingDeveloperRelease   = "PENDING_DEVELOPER_RELEASE"
	stPendingAppleRelease       = "PENDING_APPLE_RELEASE"
	stReplaced                  = "REPLACED_WITH_NEW_VERSION"
)

// Build processing states, and the review settings every version gets.
const (
	buildValid         = "VALID"
	buildFailed        = "FAILED"
	buildInvalid       = "INVALID"
	reviewNotarization = "NOTARIZATION"
	releaseManual      = "MANUAL"
)

// skillURL is the altstore-pal skill, linked from comments; %s is the repo.
const skillURL = "https://github.com/%s/blob/master/.agents/skills/altstore-pal/SKILL.md"

// FetchAttach fetches the alternative distribution package adpID and attaches
// it to the release of tag.
type FetchAttach func(ctx context.Context, adpID, tag string) error

// logger writes one line per decision.
type logger func(format string, args ...any)

// reconciler is one pass over a release. It reads App Store Connect, moves
// the release one step, and returns what the checklist has to record.
type reconciler struct {
	asc     *asc.Client
	gh      *checklist.GitHub
	attach  FetchAttach
	dryRun  bool
	owner   string // mentioned in comments
	skill   string // the altstore-pal skill, linked from comments
	log     logger
	tag     string
	version string
	app     string
	steps   map[string]bool // the steps the release had finished when the pass started
	skipped bool            // a dry run refused a write the steps after read
	now     func() time.Time
	sent    *checklist.Sent // the build the last upload sent, when recorded
	// when a pass first saw the version accepted without its package
	acceptedSince *time.Time
}

// outcome is what a pass records in the release's state: the steps it
// finished, the status it logs, one comment, a sent upload. err is returned
// after the save.
type outcome struct {
	status     string
	steps      []string
	alert      *alert
	sent       *checklist.Sent
	acceptedAt *time.Time
	forget     func(key string) bool // drops the matching keys from Notified
	err        error
}

// alert is a message to the owner, sent once per key. hold also stops the
// hourly passes until a manual run clears it.
type alert struct {
	owner, key, text string
	hold             bool
}

func newAlert(owner, key, text string, hold bool) *alert {
	return &alert{owner: owner, key: key, text: "@" + owner + ": " + text, hold: hold}
}

// snapshot is what the pass read from App Store Connect before it wrote.
type snapshot struct {
	builds   []asc.Build
	versions []asc.Version
	subs     []asc.Submission
}

// run makes one pass over the release. It returns 0 when the pass finished,
// waited, or hit a transient error the next pass retries, and 1 otherwise.
func (r *reconciler) run(ctx context.Context, submit bool) int {
	body, _, _, err := r.gh.Release(ctx, r.tag)
	if err != nil {
		return r.failStart(err)
	}
	st, ok := checklist.ReadState(body, r.tag)
	if !ok {
		r.log("error: the pal-state line in %s's release notes can't be read", r.tag)
		return 1
	}
	r.steps = map[string]bool{}
	for _, step := range st.Steps {
		r.steps[step] = true
	}
	r.sent = st.Sent
	r.acceptedSince = st.Accepted
	o := r.pass(ctx, submit)
	if o.status != "" {
		r.log("%s: %s", r.version, o.status)
	}
	state, err := save(ctx, r.gh, r.tag, o, r.log)
	if err != nil {
		// a failed message is never retried quietly; a failed save is redone by the next pass
		var ne notifyError
		if !errors.As(err, &ne) && checklist.IsTransient(err) {
			r.log("warning: saving the release state: %v; the next pass retries", err)
			return 0
		}
		r.log("error: saving the release state: %v", err)
		return 1
	}
	// nothing is asked of the owner any more, so an issue of this release closes
	if o.alert == nil && o.err == nil && state.Hold == "" {
		err := r.gh.CloseOpen(ctx, "", func(tag string) bool { return tag == r.tag })
		if refused(err) {
			r.log("would: close the issue")
		} else if checklist.IsTransient(err) {
			r.log("warning: closing the issue: %v; the next pass retries", err)
		} else if err != nil {
			r.log("error: closing the issue: %v", err)
			return 1
		}
	}
	if o.err == nil {
		return 0
	}
	if transient(o.err) {
		r.log("warning: %v; the next pass retries", o.err)
		return 0
	}
	r.log("error: %v", o.err)
	return 1
}

// failStart ends a pass that couldn't load the checklist: a transient GitHub
// error is a retry, anything else is an error.
func (r *reconciler) failStart(err error) int {
	if checklist.IsTransient(err) {
		r.log("warning: %v; the next pass retries", err)
		return 0
	}
	r.log("error: %v", err)
	return 1
}

// transient reports whether a retry of App Store Connect or GitHub may fix err.
func transient(err error) bool {
	return asc.IsTransient(err) || checklist.IsTransient(err)
}

// pass decides the next step from Apple's states. Versions, submissions and
// the package decide first; builds only set the upload box and are consulted
// when a version has to be prepared.
func (r *reconciler) pass(ctx context.Context, submit bool) outcome {
	var o outcome
	app, err := r.asc.AppID(ctx, bundleID)
	if err != nil {
		return r.fail(o, err, "app")
	}
	r.app = app
	snap := snapshot{}
	if snap.versions, err = r.asc.Versions(ctx, app); err != nil {
		return r.fail(o, err, "versions")
	}
	if snap.subs, err = r.asc.Submissions(ctx, app); err != nil {
		return r.fail(o, err, "submissions")
	}
	if snap.builds, err = r.asc.Builds(ctx, app, r.version); err != nil {
		return r.fail(o, err, "builds")
	}
	if len(snap.builds) > 0 {
		o.steps = append(o.steps, checklist.StepUpload)
	}
	if mine := findVersion(snap.versions, r.version); mine != nil {
		if inState(snap.subs, mine.ID, stUnresolved) {
			return r.rejected(o)
		}
		pkg, ok, err := r.asc.PackageID(ctx, mine.ID)
		if err != nil {
			return r.fail(o, err, "package")
		}
		if ok {
			return r.publish(ctx, o, pkg)
		}
		switch mine.State {
		case stWaiting, stInReview:
			o.status = "with Apple"
			o.forget = exactKey("rejected:" + r.version)
			return o
		case stRejected, stMetadataRejected, stInvalidBinary:
			return r.rejected(o)
		case stDeveloperRejected:
			o.status = "removed from review, not resubmitted"
			return o
		case stAccepted, stPendingAppleRelease, stReadyForDistribution, stProcessingForDistribution, stPendingDeveloperRelease:
			return r.accepted(o)
		case stReplaced:
			o.status = "replaced with a newer version, nothing to do"
			return o
		case stPrepare, stReadyForReview:
		default:
			return r.halt(o, fmt.Errorf("version %s is in a state this pass doesn't handle", r.version), "error:state",
				fmt.Sprintf("App Store Connect shows a state for %s that this pass doesn't handle. The pass holds: look at the version in [App Store Connect](https://appstoreconnect.apple.com), then run AltStore PAL by hand. See the [altstore-pal skill](%s).", r.version, r.skill))
		}
	}
	if blocker := r.blocker(snap.versions, snap.subs); blocker != nil {
		o.status = fmt.Sprintf("waiting for %s with Apple or an open message", blocker.VersionString)
		if inState(snap.subs, blocker.ID, stUnresolved) {
			o.alert = newAlert(r.owner, "blocked-by:"+blocker.VersionString,
				fmt.Sprintf("%s waits for %s, which has an open message to answer in [App Store Connect](https://appstoreconnect.apple.com) (the [altstore-pal skill](%s#a-rejection) has the steps). The pass picks it up after that.", r.version, blocker.VersionString, r.skill), false)
		}
		return o
	}
	o.forget = keyPrefix("blocked-by:")
	return r.prepareFrom(ctx, o, submit, snap)
}

// prepareFrom reads the build to prepare and checks it before any write. A
// recorded upload names its build, and only that build is used; without a
// record, the newest build decides.
func (r *reconciler) prepareFrom(ctx context.Context, o outcome, submit bool, snap snapshot) outcome {
	if r.sent != nil && !supersedes(snap.builds, r.sent.Build) {
		return r.prepareSent(ctx, o, submit, snap)
	}
	if len(snap.builds) == 0 {
		if r.steps[checklist.StepUpload] {
			o.status = "uploaded, waiting for Apple to list it"
		} else {
			o.status = "waiting for the upload"
		}
		return o
	}
	newest := snap.builds[0]
	switch newest.ProcessingState {
	case buildFailed, buildInvalid:
		return r.invalidBuild(o, newest)
	case buildValid:
	default:
		o.status = "Apple is processing the build"
		return o
	}
	build, ok := usableBuild(snap.builds)
	if !ok {
		o.status = "no usable build, see the comment"
		o.alert = newAlert(r.owner, "build-invalid:"+r.version+":"+newest.Number,
			fmt.Sprintf("Apple has no usable build of %s: the newest one has expired. Run the AltStore PAL workflow by hand with the release's `tag` and a higher `build` number. It holds until then. See the [altstore-pal skill](%s).", r.version, r.skill), true)
		return o
	}
	return r.prepareBuild(ctx, o, submit, snap, build)
}

// prepareSent prepares the build the last upload sent, and no other. Waiting,
// the day's limit and Apple's refusal are the only other outcomes.
func (r *reconciler) prepareSent(ctx context.Context, o outcome, submit bool, snap snapshot) outcome {
	sent := r.sent.Build
	build, listed := findBuild(snap.builds, sent)
	if !listed {
		if r.now().Sub(r.sent.At) < sentLimit {
			o.status = fmt.Sprintf("uploaded, waiting for Apple to list build %s", sent)
			return o
		}
		o.status = fmt.Sprintf("Apple has not listed build %s in 24 hours, see the comment", sent)
		o.alert = newAlert(r.owner, "upload-missing:"+sent,
			fmt.Sprintf("Apple has not listed build %s of %s 24 hours after its upload. Check the upload job's log and the builds in [App Store Connect](https://appstoreconnect.apple.com). Run the AltStore PAL workflow by hand with the release's `tag` and `build` %s to send it again; it holds until then. See the [altstore-pal skill](%s).", sent, r.version, sent, r.skill), true)
		return o
	}
	switch build.ProcessingState {
	case buildFailed, buildInvalid:
		return r.invalidBuild(o, build)
	case buildValid:
	default:
		o.status = "Apple is processing the build"
		return o
	}
	if build.Expired {
		o.status = "no usable build, see the comment"
		o.alert = newAlert(r.owner, "build-invalid:"+r.version+":"+build.Number,
			fmt.Sprintf("Apple's build %s of %s has expired. Run the AltStore PAL workflow by hand with the release's `tag` and a higher `build` number. It holds until then. See the [altstore-pal skill](%s).", build.Number, r.version, r.skill), true)
		return o
	}
	return r.prepareBuild(ctx, o, submit, snap, build)
}

// invalidBuild holds the pass on a build Apple refused. The hold stays until a
// new build is uploaded and run by hand.
func (r *reconciler) invalidBuild(o outcome, b asc.Build) outcome {
	o.status = fmt.Sprintf("Apple could not process build %s, see the comment", b.Number)
	o.alert = newAlert(r.owner, fmt.Sprintf("build-invalid:%s:%s", r.version, b.Number),
		fmt.Sprintf("Apple could not process build %s of %s. Run the AltStore PAL workflow by hand with the release's `tag` and a higher `build` number. It holds until then. See the [altstore-pal skill](%s).", b.Number, r.version, r.skill), true)
	return o
}

// prepareBuild reads the release notes and prepares the version with build.
func (r *reconciler) prepareBuild(ctx context.Context, o outcome, submit bool, snap snapshot, build asc.Build) outcome {
	notes, _, _, err := r.gh.Release(ctx, r.tag)
	if err != nil {
		return r.failGitHub(o, err, "release")
	}
	mine := findVersion(snap.versions, r.version)
	return r.prepare(ctx, o, submit, checklist.WhatsNew(notes), snap, mine, build)
}

// findBuild returns the listed build numbered number.
func findBuild(builds []asc.Build, number string) (asc.Build, bool) {
	for _, b := range builds {
		if sameNumber(b.Number, number) {
			return b, true
		}
	}
	return asc.Build{}, false
}

// sameNumber reports whether two build numbers are the same, part by part, so
// 30.0.02 is 30.0.2.
func sameNumber(a, b string) bool {
	_, okA := numbers(a)
	_, okB := numbers(b)
	return okA && okB && !older(a, b) && !older(b, a)
}

// supersedes reports whether Apple lists a build numbered above sent: a later
// upload by hand, which replaces the recorded one.
func supersedes(builds []asc.Build, sent string) bool {
	for _, b := range builds {
		if older(sent, b.Number) {
			return true
		}
	}
	return false
}

// prepare makes the version exist, carry the build, What's New and the
// notarization settings, and reads it back before anything says it is ready
// or sends it to review.
func (r *reconciler) prepare(ctx context.Context, o outcome, submit bool, whatsNew string, snap snapshot, mine *asc.Version, build asc.Build) outcome {
	target := mine
	if target == nil {
		if old := r.renamable(snap.versions, snap.subs); old != nil {
			v, err := r.asc.UpdateVersion(ctx, old.ID, r.version)
			if r.dry(fmt.Sprintf("rename %s to %s", old.VersionString, r.version), err) {
				return r.dryStop(o)
			}
			if err != nil {
				return r.fail(o, err, "prepare")
			}
			target = &v
		} else {
			v, err := r.asc.CreateVersion(ctx, r.app, r.version)
			if r.dry("create version "+r.version, err) {
				return r.dryStop(o)
			}
			if err != nil {
				return r.fail(o, err, "prepare")
			}
			target = &v
		}
	}
	if target.ReviewType != reviewNotarization || target.ReleaseType != releaseManual {
		_, err := r.asc.UpdateVersion(ctx, target.ID, "")
		if err != nil && !r.dry("set "+r.version+" to a notarization with a manual release", err) {
			return r.fail(o, err, "prepare")
		}
	}
	if target.BuildID != build.ID {
		err := r.asc.SetBuild(ctx, target.ID, build.ID)
		if err != nil && !r.dry("attach build "+build.Number+" to "+r.version, err) {
			return r.fail(o, err, "prepare")
		}
	}
	if err := r.setWhatsNew(ctx, target.ID, whatsNew); err != nil {
		return r.fail(o, err, "prepare")
	}
	if r.skipped {
		return r.dryStop(o)
	}
	read, err := r.asc.Version(ctx, target.ID)
	if err != nil {
		return r.fail(o, err, "readback")
	}
	if read.VersionString != r.version || read.BuildID != build.ID ||
		read.ReviewType != reviewNotarization || read.ReleaseType != releaseManual {
		return r.halt(o, fmt.Errorf("%s did not read back as prepared", r.version), "error:readback",
			fmt.Sprintf("%s did not read back from App Store Connect as prepared (version, build, notarization and manual release). The pass holds; check the version there, then run AltStore PAL by hand. See the [altstore-pal skill](%s).", r.version, r.skill))
	}
	if !submit {
		o.status = "ready in App Store Connect, waiting for the submission"
		o.alert = newAlert(r.owner, "ready:"+r.version+":"+build.Number,
			fmt.Sprintf("%s is ready in [App Store Connect](https://appstoreconnect.apple.com) (Notarization, build %s). Submit it there, or set `PAL_AUTO_SUBMIT` to `true`.", r.version, build.Number), false)
		return o
	}
	return r.submitVersion(ctx, o, target.ID, snap.subs)
}

// setWhatsNew sets the text on every localization of a version. Apple refuses
// What's New on an app's first version (409 or 422), which skips it.
func (r *reconciler) setWhatsNew(ctx context.Context, versionID, text string) error {
	locs, err := r.asc.Localizations(ctx, versionID)
	if err != nil {
		return err
	}
	for _, loc := range locs {
		if loc.WhatsNew == text {
			continue
		}
		err := r.asc.SetWhatsNew(ctx, loc.ID, text)
		if r.dry("set What's New ("+loc.Locale+")", err) {
			continue
		}
		if refusedWhatsNew(err) {
			r.log("What's New skipped: App Store Connect refuses it on an app's first version")
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// submitVersion sends the version to review. It reuses an open submission that
// is ready and holds nothing else, or creates one. Any other open item holds
// the pass.
func (r *reconciler) submitVersion(ctx context.Context, o outcome, versionID string, subs []asc.Submission) outcome {
	var open *asc.Submission
	for i := range subs {
		if holdsOther(subs[i], versionID) {
			o.status = "held, see the comment"
			o.alert = newAlert(r.owner, "error:submission",
				fmt.Sprintf("An open review submission in [App Store Connect](https://appstoreconnect.apple.com) holds an item other than %s, so %s isn't sent to review. Finish or remove that submission there, then run AltStore PAL by hand; it holds until then. See the [altstore-pal skill](%s).", r.version, r.version, r.skill), true)
			return o
		}
		if open == nil && subs[i].State == stReadyForReview {
			open = &subs[i]
		}
	}
	if open == nil {
		s, err := r.asc.CreateSubmission(ctx, r.app)
		if r.dry("create a review submission", err) {
			return r.dryStop(o)
		}
		if err != nil {
			return r.fail(o, err, "submit")
		}
		open = &s
	}
	if !slices.Contains(open.VersionIDs, versionID) {
		err := r.asc.AddVersion(ctx, open.ID, versionID)
		if r.dry("add "+r.version+" to the review submission", err) {
			return r.dryStop(o)
		}
		if err != nil {
			return r.fail(o, err, "submit")
		}
	}
	err := r.asc.Submit(ctx, open.ID, versionID)
	if err != nil && !r.dry("submit "+r.version+" to review", err) {
		return r.fail(o, err, "submit")
	}
	o.status = "submitted to Apple, waiting for its review"
	return o
}

// publish handles an accepted version whose package exists. It attaches the
// package once, then dispatches the website. Steps are saved even when a later
// step fails, so a retry skips what is done.
func (r *reconciler) publish(ctx context.Context, o outcome, pkg string) outcome {
	if !r.steps[checklist.StepAttach] {
		if r.dryRun {
			r.log("would: fetch package %s and attach it to %s", pkg, r.tag)
		} else if err := r.attach(ctx, pkg, r.tag); err != nil {
			return r.halt(o, err, "error:attach",
				fmt.Sprintf("%s was accepted, but its package could not be fetched and attached to the release. The workflow log has the script's output. The pass holds; run AltStore PAL by hand once it is fixed. See the [altstore-pal skill](%s).", r.version, r.skill))
		}
	}
	o.steps = append(o.steps, checklist.StepAttach)
	if !r.steps[checklist.StepWebsite] {
		err := r.gh.Dispatch(ctx, websiteWorkflow, "master")
		if err != nil && !r.dry("dispatch "+websiteWorkflow+" on master", err) {
			return r.failGitHub(o, err, "website")
		}
		o.steps = append(o.steps, checklist.StepWebsite)
	}
	o.status = "published, the website is deploying"
	return o
}

// rejected is a version Apple turned down, or one whose submission has an open
// message. The API carries no Apple text, so the pass only waits.
func (r *reconciler) rejected(o outcome) outcome {
	o.status = "rejected by Apple, answer it in App Store Connect"
	o.alert = newAlert(r.owner, "rejected:"+r.version,
		fmt.Sprintf("App Store Connect rejected %s, or its submission has an open message. The API doesn't carry Apple's text, so read it in [App Store Connect](https://appstoreconnect.apple.com) and answer there (the [altstore-pal skill](%s#a-rejection) has the steps). This pass keeps watching and picks up a resubmission.", r.version, r.skill), false)
	return o
}

// blocker returns the older version this one waits for: one in review, or one
// with an open message. Apple's states decide, not the boxes.
func (r *reconciler) blocker(versions []asc.Version, subs []asc.Submission) *asc.Version {
	for i := range versions {
		v := &versions[i]
		if !older(v.VersionString, r.version) {
			continue
		}
		if v.State == stWaiting || v.State == stInReview || inState(subs, v.ID, stUnresolved) {
			return v
		}
	}
	return nil
}

// renamable returns the newest older version that is still editable and in
// no submission. The pass gives it this number instead of creating a version,
// which never lowers a number.
func (r *reconciler) renamable(versions []asc.Version, subs []asc.Submission) *asc.Version {
	var best *asc.Version
	for i := range versions {
		v := &versions[i]
		if !older(v.VersionString, r.version) || !editable(v.State) || inAnySubmission(subs, v.ID) {
			continue
		}
		if best == nil || older(best.VersionString, v.VersionString) {
			best = v
		}
	}
	return best
}

// accepted waits for Apple's package. A version still without one a day after
// it was first seen gets one comment, asking for the marketplace link.
func (r *reconciler) accepted(o outcome) outcome {
	o.status = "accepted, waiting for Apple's package"
	if r.acceptedSince == nil {
		now := r.now()
		o.acceptedAt = &now
		return o
	}
	if r.now().Sub(*r.acceptedSince) < packageLimit {
		return o
	}
	o.alert = newAlert(r.owner, "no-package:"+r.version,
		fmt.Sprintf("Apple accepted %s, but its package isn't in App Store Connect a day later. Check that the marketplace is linked in [App Store Connect](https://appstoreconnect.apple.com); the pass keeps waiting. See the [altstore-pal skill](%s).", r.version, r.skill), false)
	return o
}

// fail records an App Store Connect error. A transient one only ends the pass;
// a 401 or 403 needs the key's role fixed; anything else holds the pass.
func (r *reconciler) fail(o outcome, err error, step string) outcome {
	switch {
	case asc.IsTransient(err):
		o.err = err
		o.status = retryStatus
		return o
	case asc.IsForbidden(err):
		return r.halt(o, err, "forbidden",
			fmt.Sprintf("App Store Connect refused the key: %s. Its role must be App Manager or Admin, and it must not be revoked. The pass holds; run AltStore PAL by hand once it is fixed. See the [altstore-pal skill](%s).", describe(err), r.skill))
	default:
		return r.halt(o, err, "error:"+step,
			fmt.Sprintf("%s stopped at the %s step: %s. The pass holds; run AltStore PAL by hand once it is fixed. See the [altstore-pal skill](%s).", r.version, step, describe(err), r.skill))
	}
}

// failGitHub records a GitHub error. A transient one only ends the pass;
// anything else holds it, with a comment naming the step.
func (r *reconciler) failGitHub(o outcome, err error, step string) outcome {
	if checklist.IsTransient(err) {
		o.err = err
		o.status = retryStatus
		return o
	}
	return r.halt(o, err, "error:"+step,
		fmt.Sprintf("%s stopped at the %s step, because GitHub refused the request. The pass holds; run AltStore PAL by hand once it is fixed. See the [altstore-pal skill](%s).", r.version, step, r.skill))
}

// halt records a step the pass can't do: the error is returned, the status
// says so, and one comment holds the pass.
func (r *reconciler) halt(o outcome, err error, key, text string) outcome {
	o.err = err
	o.status = "stopped, see the comment"
	o.alert = newAlert(r.owner, key, text, true)
	return o
}

// dry reports whether err is a write the dry run refused. The pass logs it and
// goes on; the steps that would read it back are skipped.
func (r *reconciler) dry(what string, err error) bool {
	if !refused(err) {
		return false
	}
	r.log("would: %s", what)
	r.skipped = true
	return true
}

// dryStop ends a dry-run pass at a write whose result the next steps read back.
func (r *reconciler) dryStop(o outcome) outcome {
	r.log("dry run: stopped here, the steps after this one would read back what was refused")
	return o
}

// notifyError is a message that failed after the state recorded its key: the
// key is saved, so the message is never sent again and the run must fail.
type notifyError struct{ err error }

func (e notifyError) Error() string { return e.err.Error() }
func (e notifyError) Unwrap() error { return e.err }

// save records one pass in the release's state line, in one edit. A new key is
// sent to the owner only after the edit records it, so a failed save tells
// nobody. It returns the state it wrote, or would have written.
func save(ctx context.Context, gh *checklist.GitHub, tag string, o outcome, log logger) (checklist.State, error) {
	var st checklist.State
	newKey, broken := false, false
	err := gh.EditRelease(ctx, tag, func(notes string) string {
		cur, ok := checklist.ReadState(notes, tag)
		if !ok {
			broken = true
			return notes
		}
		st = cur
		if o.sent != nil {
			st.Sent = o.sent
		}
		for _, step := range o.steps {
			st.Finish(step)
		}
		if o.forget != nil {
			st.Notified = slices.DeleteFunc(st.Notified, o.forget)
		}
		if o.acceptedAt != nil && st.Accepted == nil {
			st.Accepted = o.acceptedAt
		}
		if o.alert != nil {
			if !slices.Contains(st.Notified, o.alert.key) {
				st.Notified = append(st.Notified, o.alert.key)
				newKey = true
			}
			if o.alert.hold {
				st.Hold = o.alert.key
			}
		}
		return checklist.WriteState(notes, tag, st)
	})
	if refused(err) {
		log("would: save the release state")
	} else if err != nil {
		return st, err
	}
	if broken {
		return st, errors.New("the pal-state line can't be read any more, so nothing was saved")
	}
	if newKey {
		err := gh.Notify(ctx, tag, o.alert.owner, o.alert.text)
		if refused(err) {
			log("would: comment %s", o.alert.key)
		} else if err != nil {
			return st, notifyError{err}
		}
	}
	return st, nil
}

// exactKey returns a filter for the one comment key.
func exactKey(key string) func(string) bool {
	return func(k string) bool { return k == key }
}

// keyPrefix returns a filter for the comment keys that start with prefix.
func keyPrefix(prefix string) func(string) bool {
	return func(k string) bool { return strings.HasPrefix(k, prefix) }
}

// refused reports whether err is a write that a dry run refused.
func refused(err error) bool {
	return errors.Is(err, asc.ErrDryRun) || errors.Is(err, checklist.ErrDryRun)
}

// refusedWhatsNew reports Apple refusing What's New on a first version.
func refusedWhatsNew(err error) bool {
	var apiErr *asc.Error
	return errors.As(err, &apiErr) && (apiErr.Status == 409 || apiErr.Status == 422)
}

// describe says what failed, for a comment: Apple's error codes and details,
// never the reply itself.
func describe(err error) string {
	var apiErr *asc.Error
	switch {
	case errors.As(err, &apiErr):
		text := fmt.Sprintf("App Store Connect replied HTTP %d", apiErr.Status)
		if len(apiErr.Codes) > 0 {
			text += " (" + strings.Join(apiErr.Codes, ", ") + ")"
		}
		if len(apiErr.Details) > 0 {
			text += ": " + strings.Join(apiErr.Details, "; ")
		}
		return text
	case errors.Is(err, asc.ErrNotNotarization):
		return "the version is not a notarization, so it isn't sent to review"
	case errors.Is(err, asc.ErrNotSole):
		return "the submission holds other items, so it isn't sent to review"
	default:
		return "the request failed, see the workflow log"
	}
}

// findVersion returns the version with the version string, or nil.
func findVersion(versions []asc.Version, versionString string) *asc.Version {
	for i := range versions {
		if versions[i].VersionString == versionString {
			return &versions[i]
		}
	}
	return nil
}

// usableBuild returns the newest build that is valid and not expired. builds
// come newest first.
func usableBuild(builds []asc.Build) (asc.Build, bool) {
	for _, b := range builds {
		if b.ProcessingState == buildValid && !b.Expired {
			return b, true
		}
	}
	return asc.Build{}, false
}

// editable reports whether a version is still with the owner, not with Apple.
func editable(state string) bool {
	switch state {
	case stPrepare, stReadyForReview, stDeveloperRejected, stRejected, stMetadataRejected, stInvalidBinary:
		return true
	}
	return false
}

// holdsOther reports whether a submission holds an item that isn't versionID.
func holdsOther(s asc.Submission, versionID string) bool {
	if s.OtherItems > 0 {
		return true
	}
	for _, id := range s.VersionIDs {
		if id != versionID {
			return true
		}
	}
	return false
}

// inState reports whether a submission in state holds the version.
func inState(subs []asc.Submission, versionID, state string) bool {
	for _, s := range subs {
		if s.State == state && slices.Contains(s.VersionIDs, versionID) {
			return true
		}
	}
	return false
}

// inAnySubmission reports whether an open submission holds the version.
func inAnySubmission(subs []asc.Submission, versionID string) bool {
	for _, s := range subs {
		if slices.Contains(s.VersionIDs, versionID) {
			return true
		}
	}
	return false
}

// older reports whether version string a is lower than b, comparing the
// numbers between the dots.
func older(a, b string) bool {
	x, okA := numbers(a)
	y, okB := numbers(b)
	if !okA || !okB {
		return false
	}
	for i := range max(len(x), len(y)) {
		if xi, yi := at(x, i), at(y, i); xi != yi {
			return xi < yi
		}
	}
	return false
}

func numbers(v string) ([]int, bool) {
	var out []int
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func at(s []int, i int) int {
	if i < len(s) {
		return s[i]
	}
	return 0
}
